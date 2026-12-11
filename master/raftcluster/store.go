package raftcluster

import (
	"bytes"
	"encoding/binary"
	"encoding/gob"
	"fmt"
	"time"

	"github.com/boltdb/bolt"
	hraft "github.com/hashicorp/raft"
)

// boltStore 用独立的 BoltDB 文件同时实现 raft.LogStore 与 raft.StableStore。
// 与业务数据 db 分离，避免 raft 元数据/日志污染状态机，也便于单独备份。
type boltStore struct {
	db *bolt.DB
}

var (
	bucketLogs   = []byte("logs")
	bucketStable = []byte("stable")
)

func openBoltStore(path string) (*boltStore, error) {
	db, err := bolt.Open(path, 0600, nil)
	if err != nil {
		return nil, fmt.Errorf("打开 raft store %s 失败: %w", path, err)
	}
	err = db.Update(func(tx *bolt.Tx) error {
		if _, e := tx.CreateBucketIfNotExists(bucketLogs); e != nil {
			return e
		}
		_, e := tx.CreateBucketIfNotExists(bucketStable)
		return e
	})
	if err != nil {
		_ = db.Close()
		return nil, err
	}
	return &boltStore{db: db}, nil
}

func (s *boltStore) Close() error { return s.db.Close() }

// ---------- LogStore ----------

func (s *boltStore) FirstIndex() (uint64, error) {
	var idx uint64
	err := s.db.View(func(tx *bolt.Tx) error {
		c := tx.Bucket(bucketLogs).Cursor()
		k, _ := c.First()
		if k != nil {
			idx = binary.BigEndian.Uint64(k)
		}
		return nil
	})
	return idx, err
}

func (s *boltStore) LastIndex() (uint64, error) {
	var idx uint64
	err := s.db.View(func(tx *bolt.Tx) error {
		c := tx.Bucket(bucketLogs).Cursor()
		k, _ := c.Last()
		if k != nil {
			idx = binary.BigEndian.Uint64(k)
		}
		return nil
	})
	return idx, err
}

func encodeUint64(v uint64) []byte {
	b := make([]byte, 8)
	binary.BigEndian.PutUint64(b, v)
	return b
}

func (s *boltStore) GetLog(index uint64, log *hraft.Log) error {
	return s.db.View(func(tx *bolt.Tx) error {
		v := tx.Bucket(bucketLogs).Get(encodeUint64(index))
		if v == nil {
			return hraft.ErrLogNotFound
		}
		return decodeLog(v, log)
	})
}

func (s *boltStore) StoreLog(log *hraft.Log) error { return s.StoreLogs([]*hraft.Log{log}) }

func (s *boltStore) StoreLogs(logs []*hraft.Log) error {
	return s.db.Update(func(tx *bolt.Tx) error {
		b := tx.Bucket(bucketLogs)
		for _, l := range logs {
			v, err := encodeLog(l)
			if err != nil {
				return err
			}
			if err := b.Put(encodeUint64(l.Index), v); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *boltStore) DeleteRange(min, max uint64) error {
	return s.db.Update(func(tx *bolt.Tx) error {
		b := tx.Bucket(bucketLogs)
		c := b.Cursor()
		minK, maxK := encodeUint64(min), encodeUint64(max)
		for k, _ := c.Seek(minK); k != nil && compareBytes(k, maxK) <= 0; k, _ = c.Next() {
			if err := c.Delete(); err != nil {
				return err
			}
		}
		return nil
	})
}

func compareBytes(a, b []byte) int {
	for i := 0; i < len(a) && i < len(b); i++ {
		if a[i] < b[i] {
			return -1
		}
		if a[i] > b[i] {
			return 1
		}
	}
	if len(a) < len(b) {
		return -1
	}
	if len(a) > len(b) {
		return 1
	}
	return 0
}

// ---------- StableStore ----------

func (s *boltStore) Set(key []byte, val []byte) error {
	return s.db.Update(func(tx *bolt.Tx) error {
		return tx.Bucket(bucketStable).Put(key, val)
	})
}

func (s *boltStore) Get(key []byte) ([]byte, error) {
	var out []byte
	err := s.db.View(func(tx *bolt.Tx) error {
		v := tx.Bucket(bucketStable).Get(key)
		if v != nil {
			out = append([]byte(nil), v...) // 拷贝出事务，避免引用失效
		}
		return nil
	})
	return out, err
}

func (s *boltStore) SetUint64(key []byte, val uint64) error {
	return s.Set(key, encodeUint64(val))
}

func (s *boltStore) GetUint64(key []byte) (uint64, error) {
	v, err := s.Get(key)
	if err != nil || len(v) != 8 {
		return 0, err
	}
	return binary.BigEndian.Uint64(v), nil
}

// raftLogGob 是 raft.Log 的可序列化镜像（raft.Log 本身含大量不可序列化字段）。
type raftLogGob struct {
	Index      uint64
	Term       uint64
	Type       uint8
	Data       []byte
	Extensions []byte
	AppendedAt int64
}

func encodeLog(l *hraft.Log) ([]byte, error) {
	g := &raftLogGob{
		Index:      l.Index,
		Term:       l.Term,
		Type:       uint8(l.Type),
		Data:       l.Data,
		Extensions: l.Extensions,
		AppendedAt: l.AppendedAt.UnixNano(),
	}
	var buf bytes.Buffer
	if err := gob.NewEncoder(&buf).Encode(g); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func decodeLog(data []byte, l *hraft.Log) error {
	g := &raftLogGob{}
	if err := gob.NewDecoder(bytes.NewReader(data)).Decode(g); err != nil {
		return err
	}
	l.Index = g.Index
	l.Term = g.Term
	l.Type = hraft.LogType(g.Type)
	l.Data = g.Data
	l.Extensions = g.Extensions
	if g.AppendedAt > 0 {
		l.AppendedAt = time.Unix(0, g.AppendedAt)
	}
	return nil
}
