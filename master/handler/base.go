package handler

import (
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/mangenotwork/commander/common/protocol"

	"github.com/gin-gonic/gin"
)

// UDPResponseTimeout 等待 slave 通过 UDP 回包的最长时间。
//
// 之前这里没有任何超时：当 slave 离线、丢包或响应协程异常时，HTTP 处理器会
// 永久阻塞在 <-tx.Err / <-tx.Data 上。浏览器对同一个主机只有 6 个并发连接，
// 几个卡死的请求就足以占满连接池，表现为页面一直转圈、整个 master 页面“卡死”。
// 因此所有等待 UDP 响应的 HTTP 请求都必须有超时兜底。
const UDPResponseTimeout = 5 * time.Second

// WaitUDPResponse 等待一次 UDP 请求的响应，超时返回错误。
// 返回值 err 为 nil 时，data 是 slave 回传的数据。
func WaitUDPResponse(tx *protocol.Tx, timeout time.Duration) (interface{}, error) {
	if tx == nil {
		return nil, errors.New("udp 请求上下文为空")
	}
	if timeout <= 0 {
		timeout = UDPResponseTimeout
	}
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	for {
		select {
		case err := <-tx.Err:
			if err != nil {
				return nil, err
			}
			// nil 错误没有实际数据，继续等待或超时
		case data := <-tx.Data:
			return data, nil
		case <-tx.Done:
			return nil, errors.New("udp 请求已结束")
		case <-timer.C:
			return nil, fmt.Errorf("等待 slave 响应超时（%s）", timeout)
		}
	}
}

// ResponseJson 统一接口输出
type ResponseJson struct {
	Code      int64       `json:"code"`
	Msg       string      `json:"msg"`
	Body      interface{} `json:"body"`
	TimeStamp int64       `json:"timeStamp"`
}

// Body 具体数据模型
type Body struct {
	Count int         `json:"count"`
	Data  interface{} `json:"data"`
}

// APIOutPut 统一接口输出方法
func APIOutPut(c *gin.Context, code int64, count int, data interface{}, msg string) {
	resp := &ResponseJson{
		Code:      code,
		Msg:       msg,
		TimeStamp: time.Now().Unix(),
	}
	resp.Body = Body{
		Count: count,
		Data:  data,
	}
	c.IndentedJSON(http.StatusOK, resp)
	return
}
