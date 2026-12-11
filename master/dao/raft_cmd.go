package dao

import (
	"encoding/json"
	"fmt"

	"github.com/boltdb/bolt"
)

// 本文件定义 Raft 复制的日志命令，以及"把命令应用到本地 BoltDB"的执行器。
//
// 分层设计（避免循环依赖与递归死锁）：
//   - 本文件在 dao 包：定义命令结构 + ApplyCommand（纯 DB 操作，不依赖 raft）
//   - master/raftcluster 包的 FSM.Apply() 收到日志后调用 dao.ApplyCommand
//   - public 写函数（Set/Delete/...）在集群模式下先经 raft.Apply 提交，
//     再统一由 FSM 回调本文件的 local* 函数落库
//
// 关键：ApplyCommand 只能调用 local* 函数，绝不能调用 public 写函数，
// 否则会在 raft 的 Apply 线程里重入 raft.Apply 造成死锁。

// LogOp 日志命令类型
type LogOp uint8

const (
	OpPut              LogOp = 1 // 写 data.db 的 bucket/key/value
	OpDelete           LogOp = 2 // 删 data.db 的 bucket/key
	OpCreateBucket     LogOp = 3 // 建 data.db 的 bucket
	OpDeleteBucket     LogOp = 4 // 删 data.db 的 bucket
	OpPerfPut          LogOp = 5 // 写 performance.db（含自动建 bucket）
	OpPerfDelete       LogOp = 6 // 删 performance.db 的 key
	OpPerfDeleteKeys   LogOp = 7 // 批量删 performance.db 的 key
	OpPerfDeleteBucket LogOp = 8 // 删 performance.db 的整个 bucket
)

// LogCommand 一条可复制的写命令。读操作不入 Raft（直接读本地状态机）。
type LogCommand struct {
	Op     LogOp    `json:"op"`
	Bucket string   `json:"bucket"`
	Key    string   `json:"key,omitempty"`
	Value  []byte   `json:"value,omitempty"`
	Keys   []string `json:"keys,omitempty"`
}

// Encode 序列化命令为 Raft 日志 payload
func (c *LogCommand) Encode() ([]byte, error) { return json.Marshal(c) }

// DecodeCommand 反序列化
func DecodeCommand(data []byte) (*LogCommand, error) {
	c := &LogCommand{}
	if err := json.Unmarshal(data, c); err != nil {
		return nil, err
	}
	return c, nil
}

// ApplyCommand 把一条命令应用到本地 BoltDB。这是 FSM 的唯一落库入口。
func ApplyCommand(c *LogCommand) error {
	if c == nil {
		return fmt.Errorf("空的日志命令")
	}
	switch c.Op {
	case OpPut:
		return localPut(c.Bucket, c.Key, c.Value)
	case OpDelete:
		return localDelete(c.Bucket, c.Key)
	case OpCreateBucket:
		return localCreateBucket(c.Bucket)
	case OpDeleteBucket:
		return localDeleteBucket(c.Bucket)
	case OpPerfPut:
		return localPerfPut(c.Bucket, c.Key, c.Value)
	case OpPerfDelete:
		return localPerfDelete(c.Bucket, c.Key)
	case OpPerfDeleteKeys:
		return localPerfDeleteKeys(c.Bucket, c.Keys)
	case OpPerfDeleteBucket:
		return localPerfDeleteBucket(c.Bucket)
	default:
		return fmt.Errorf("未知的日志命令类型: %d", c.Op)
	}
}

// ---------------------------------------------------------------------------
// 以下 local* 函数是纯本地写实现，只被 ApplyCommand 调用。
// public 写函数（base.go / user.go / performance.go / project_docker.go）
// 构造 LogCommand 后走 submitOrLocal，最终也汇聚到这些 local* 函数。
// ---------------------------------------------------------------------------

func localPut(bucket, key string, value []byte) error {
	db := OpenDB()
	return db.Update(func(tx *bolt.Tx) error {
		b := tx.Bucket([]byte(bucket))
		if b == nil {
			var err error
			b, err = tx.CreateBucket([]byte(bucket)) // 兼容动态 bucket
			if err != nil {
				return err
			}
		}
		return b.Put([]byte(key), value)
	})
}

func localDelete(bucket, key string) error {
	db := OpenDB()
	return db.Update(func(tx *bolt.Tx) error {
		b := tx.Bucket([]byte(bucket))
		if b == nil {
			return fmt.Errorf("未获取到表 %s", bucket)
		}
		return b.Delete([]byte(key))
	})
}

func localCreateBucket(bucket string) error {
	db := OpenDB()
	return db.Update(func(tx *bolt.Tx) error {
		_, err := tx.CreateBucketIfNotExists([]byte(bucket))
		return err
	})
}

func localDeleteBucket(bucket string) error {
	db := OpenDB()
	return db.Update(func(tx *bolt.Tx) error {
		if tx.Bucket([]byte(bucket)) == nil {
			return nil
		}
		return tx.DeleteBucket([]byte(bucket))
	})
}

func localPerfPut(bucket, key string, value []byte) error {
	db := OpenPerformanceDB()
	return db.Update(func(tx *bolt.Tx) error {
		b := tx.Bucket([]byte(bucket))
		if b == nil {
			var err error
			b, err = tx.CreateBucket([]byte(bucket))
			if err != nil {
				return err
			}
		}
		return b.Put([]byte(key), value)
	})
}

func localPerfDelete(bucket, key string) error {
	db := OpenPerformanceDB()
	return db.Update(func(tx *bolt.Tx) error {
		b := tx.Bucket([]byte(bucket))
		if b == nil {
			return fmt.Errorf("未获取到表 %s", bucket)
		}
		return b.Delete([]byte(key))
	})
}

func localPerfDeleteKeys(bucket string, keys []string) error {
	if len(keys) == 0 {
		return nil
	}
	db := OpenPerformanceDB()
	return db.Update(func(tx *bolt.Tx) error {
		b := tx.Bucket([]byte(bucket))
		if b == nil {
			return fmt.Errorf("未获取到表 %s", bucket)
		}
		for _, k := range keys {
			if err := b.Delete([]byte(k)); err != nil {
				return err
			}
		}
		return nil
	})
}

func localPerfDeleteBucket(bucket string) error {
	db := OpenPerformanceDB()
	return db.Update(func(tx *bolt.Tx) error {
		if tx.Bucket([]byte(bucket)) == nil {
			return nil
		}
		return tx.DeleteBucket([]byte(bucket))
	})
}
