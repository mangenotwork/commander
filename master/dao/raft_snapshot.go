package dao

import (
	"encoding/gob"
	"fmt"
	"io"

	"github.com/boltdb/bolt"
)

// 本文件实现 Raft 状态机的快照序列化与恢复。
// 采用可移植的逻辑格式（bucket -> key -> value），而非直接拷贝 bolt 文件，
// 这样快照与 bolt 版本/平台无关，也只复制 data.db（业务状态机），
// performance.db（时序监控数据）体积大且不参与一致性，快照不包含它。

type snapshotData struct {
	Buckets map[string]map[string][]byte
}

// WriteSnapshotTo 把当前 data.db 的一致性快照写入 w（raft.SnapshotSink 实现了 io.Writer）。
func WriteSnapshotTo(w io.Writer) error {
	snap := &snapshotData{Buckets: make(map[string]map[string][]byte)}
	db := OpenDB()
	err := db.View(func(tx *bolt.Tx) error {
		return tx.ForEach(func(name []byte, b *bolt.Bucket) error {
			kv := make(map[string][]byte)
			if err := b.ForEach(func(k, v []byte) error {
				if v != nil { // 跳过嵌套 bucket
					kv[string(k)] = append([]byte(nil), v...)
				}
				return nil
			}); err != nil {
				return err
			}
			snap.Buckets[string(name)] = kv
			return nil
		})
	})
	if err != nil {
		return err
	}
	return gob.NewEncoder(w).Encode(snap)
}

// RestoreFrom 从快照恢复 data.db：在一个写事务内重建所有 bucket 与数据。
// 注意：调用方应确保此时没有业务写入；raft 的 Restore 语义天然满足这一点。
func RestoreFrom(r io.Reader) error {
	snap := &snapshotData{}
	if err := gob.NewDecoder(r).Decode(snap); err != nil {
		return fmt.Errorf("解码快照失败: %w", err)
	}
	db := OpenDB()
	return db.Update(func(tx *bolt.Tx) error {
		// 删除快照中不存在的 bucket
		for _, name := range TableAll {
			if _, ok := snap.Buckets[name]; !ok {
				if tx.Bucket([]byte(name)) != nil {
					if err := tx.DeleteBucket([]byte(name)); err != nil {
						return err
					}
				}
			}
		}
		// 重建每个 bucket
		for name, kv := range snap.Buckets {
			b := tx.Bucket([]byte(name))
			if b == nil {
				var err error
				b, err = tx.CreateBucket([]byte(name))
				if err != nil {
					return err
				}
			} else {
				// 清空已有 bucket
				if err := tx.DeleteBucket([]byte(name)); err != nil {
					return err
				}
				var e error
				b, e = tx.CreateBucket([]byte(name))
				if e != nil {
					return e
				}
			}
			for k, v := range kv {
				if err := b.Put([]byte(k), v); err != nil {
					return err
				}
			}
		}
		return nil
	})
}
