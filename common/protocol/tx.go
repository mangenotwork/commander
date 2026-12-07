package protocol

import (
	"fmt"
	"sync"
)

// Tx 输出 chan
//
// 说明：这里的 channel 使用带缓冲（容量 1）的设计，并且 Close 时只关闭 Done，
// 不再关闭 Data/Err/Stop。原因：
//   - HTTP 请求超时返回后，slave 的 UDP 响应可能仍在路上，处理器随后会向
//     tx.Data / tx.Err 发送数据；如果 Close 关闭了这些 channel，就会触发
//     “send on closed channel” panic，直接导致 master 进程崩溃。
//   - 每个请求 ID 只会收到一次响应，容量为 1 的缓冲足以保证发送方不会阻塞。
type Tx struct {
	Data chan interface{}
	Err  chan error
	Stop chan int
	// Done 在请求关闭（Close）时被关闭，可用于通知还需要退出的协程
	Done      chan struct{}
	closeOnce sync.Once
}

var TXMap = make(map[string]*Tx)
var TXMapMutex sync.Mutex

func Set(request string) {
	TXMapMutex.Lock()
	defer TXMapMutex.Unlock()
	// 同一个请求 ID 理论上不会重复，如果重复则先关闭旧请求，避免内存泄漏
	if old, ok := TXMap[request]; ok {
		old.close()
	}
	TXMap[request] = &Tx{
		Data: make(chan interface{}, 1),
		Err:  make(chan error, 1),
		Stop: make(chan int, 1),
		Done: make(chan struct{}),
	}
}

func Get(request string) (*Tx, error) {
	TXMapMutex.Lock()
	defer TXMapMutex.Unlock()
	tx, ok := TXMap[request]
	if ok {
		return tx, nil
	}
	return nil, fmt.Errorf("请求ID已经过期")
}

// Close 关闭并移除一个请求。
// 注意：不关闭 Data/Err/Stop，避免响应协程向其发送数据时 panic；
// Done 会被关闭，等待方可用 <-tx.Done 感知请求已经结束。
func Close(request string) {
	TXMapMutex.Lock()
	tx, ok := TXMap[request]
	if ok {
		delete(TXMap, request)
	}
	TXMapMutex.Unlock()
	if ok && tx != nil {
		tx.close()
	}
}

func (tx *Tx) close() {
	if tx == nil {
		return
	}
	tx.closeOnce.Do(func() {
		if tx.Done != nil {
			close(tx.Done)
		}
	})
}

// SendData 发送响应结果；非阻塞，请求已经关闭或缓冲已满时直接丢弃
func (tx *Tx) SendData(data interface{}) {
	if tx == nil {
		return
	}
	select {
	case tx.Data <- data:
	case <-tx.Done:
	default:
	}
}

// SendErr 发送错误结果；非阻塞，请求已经关闭或缓冲已满时直接丢弃
func (tx *Tx) SendErr(err error) {
	if tx == nil {
		return
	}
	select {
	case tx.Err <- err:
	case <-tx.Done:
	default:
	}
}

// SendStop 通知 WebSocket 等长连接协程退出；非阻塞
func (tx *Tx) SendStop() {
	if tx == nil {
		return
	}
	select {
	case tx.Stop <- 1:
	case <-tx.Done:
	default:
	}
}
