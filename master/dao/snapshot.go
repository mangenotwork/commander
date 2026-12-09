package dao

import (
	"encoding/json"

	"github.com/boltdb/bolt"
	"github.com/mangenotwork/commander/common/entity"
	"github.com/mangenotwork/commander/common/logger"
)

// TABLE_SlaveSnapshot 被删除 slave 服务器的数据快照表
const TABLE_SlaveSnapshot = "slave_snapshot"

type DaoSlaveSnapshot struct{}

func (dao *DaoSlaveSnapshot) Set(data *entity.SlaveSnapshot) error {
	if data == nil || data.ID == "" {
		return nil
	}
	return Set(TABLE_SlaveSnapshot, data.ID, data)
}

func (dao *DaoSlaveSnapshot) Get(id string) (*entity.SlaveSnapshot, error) {
	var data *entity.SlaveSnapshot
	err := Get(TABLE_SlaveSnapshot, id, &data)
	if err != nil {
		return nil, err
	}
	return data, nil
}

func (dao *DaoSlaveSnapshot) GetALL() ([]*entity.SlaveSnapshot, error) {
	data := make([]*entity.SlaveSnapshot, 0)
	db := OpenDB()
	err := db.View(func(tx *bolt.Tx) error {
		b := tx.Bucket([]byte(TABLE_SlaveSnapshot))
		if b == nil {
			return nil
		}
		c := b.Cursor()
		for k, v := c.First(); k != nil; k, v = c.Next() {
			item := &entity.SlaveSnapshot{}
			if err := json.Unmarshal(v, item); err != nil {
				logger.Error(err)
				continue
			}
			if item.ID == "" {
				item.ID = string(k)
			}
			data = append(data, item)
		}
		return nil
	})
	return data, err
}

func (dao *DaoSlaveSnapshot) Delete(id string) error {
	return Delete(TABLE_SlaveSnapshot, id)
}
