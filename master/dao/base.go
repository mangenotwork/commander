package dao

import (
	"encoding/json"
	"fmt"
	"sync"
	"time"

	"github.com/boltdb/bolt"
	"github.com/mangenotwork/commander/common/conf"
	"github.com/mangenotwork/commander/common/logger"
	"github.com/mangenotwork/commander/common/utils"
)

var TableAll = []string{TABLE_Slave, TABLE_Task, TABLE_Executable, TABLE_Project_Executable, TABLE_Project_Docker,
	TABLE_Gateway, TABLE_User, TABLE_MonitorRule, SlaveTABLE_ExecutableTask, TABLE_MonitorAlarm, TABLE_Operate,
	TABLE_HttpsProxy, TABLE_Socket5Proxy, TABLE_TCPForward, TABLE_Security}

// ----------------------------------------------------------
// 嵌入式数据库句柄管理
//
// 说明：boltdb 的正确用法是整个进程共享一个 *bolt.DB，而不是每次读写都
// Open/Close。旧实现每次操作打开并关闭数据库，在并发请求（尤其是审计日志
// 异步写入）时会出现锁竞争，Windows 上甚至会触发 bolt 的 funlock 错误，
// 导致后续请求无法打开数据库。
// 这里改为进程内单例，打开一次后一直复用，事务本身由 bolt 保证并发安全。
// ----------------------------------------------------------

var (
	masterDBOnce sync.Once
	masterDB     *bolt.DB
	masterDBErr  error

	performanceDBOnce sync.Once
	performanceDB     *bolt.DB
	performanceDBErr  error
)

// OpenDB 返回共享的 master 数据库句柄（进程内只打开一次）
func OpenDB() *bolt.DB {
	masterDBOnce.Do(func() {
		masterDB, masterDBErr = bolt.Open(conf.MasterConf.DBPath.Data, 0600, &bolt.Options{
			Timeout: 10 * time.Second,
		})
		if masterDBErr != nil {
			logger.Panic("打开 master 数据库失败: ", masterDBErr)
		}
	})
	if masterDBErr != nil {
		logger.Panic("打开 master 数据库失败: ", masterDBErr)
	}
	return masterDB
}

// OpenPerformanceDB 返回共享的性能采集数据库句柄（进程内只打开一次）
func OpenPerformanceDB() *bolt.DB {
	performanceDBOnce.Do(func() {
		performanceDB, performanceDBErr = bolt.Open(conf.MasterConf.DBPath.Performance, 0600, &bolt.Options{
			Timeout: 10 * time.Second,
		})
		if performanceDBErr != nil {
			logger.Panic("打开性能数据库失败: ", performanceDBErr)
		}
	})
	if performanceDBErr != nil {
		logger.Panic("打开性能数据库失败: ", performanceDBErr)
	}
	return performanceDB
}

// CreateTable 创建普通数据表
func CreateTable(table string) error {
	db := OpenDB()
	return db.Update(func(tx *bolt.Tx) error {
		if tx.Bucket([]byte(table)) == nil {
			_, err := tx.CreateBucket([]byte(table))
			if err != nil {
				logger.Error(err)
				return err
			}
		}
		return nil
	})
}

// DBInit 初始化数据库表
func DBInit() {
	db := OpenDB()
	for _, table := range TableAll {
		err := db.Update(func(tx *bolt.Tx) error {
			if tx.Bucket([]byte(table)) == nil {
				_, err := tx.CreateBucket([]byte(table))
				if err != nil {
					return err
				}
			}
			return nil
		})
		if err != nil {
			logger.Panic(err)
		}
	}
}

// HasTable 表是否存在
func HasTable(table string) bool {
	var rse = false
	db := OpenDB()
	_ = db.View(func(tx *bolt.Tx) error {
		if tx.Bucket([]byte(table)) != nil {
			rse = true
		}
		return nil
	})
	return rse
}

// CreatePerformanceTable 创建性能采集表
func CreatePerformanceTable(table string) {
	db := OpenPerformanceDB()
	err := db.Update(func(tx *bolt.Tx) error {
		if tx.Bucket([]byte(table)) == nil {
			_, err := tx.CreateBucket([]byte(table))
			if err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		logger.Panic(err)
	}
}

// ClearTable 清空（删除）一个表
func ClearTable(table string) error {
	db := OpenDB()
	return db.Update(func(tx *bolt.Tx) error {
		return tx.DeleteBucket([]byte(table))
	})
}

// Delete 删除一个 key
func Delete(table, key string) error {
	db := OpenDB()
	if db == nil {
		logger.Error("OpenDB is fail.")
		return fmt.Errorf("OpenDB is fail.")
	}
	return db.Update(func(tx *bolt.Tx) error {
		b := tx.Bucket([]byte(table))
		if b == nil {
			logger.Error("未获取到表 ", table)
			return fmt.Errorf("未获取到表 %s", table)
		}
		return b.Delete([]byte(key))
	})
}

// PerformanceDelete 删除性能表中的一个 key
func PerformanceDelete(table, key string) error {
	db := OpenPerformanceDB()
	if db == nil {
		logger.Error("OpenPerformanceDB is fail.")
		return fmt.Errorf("OpenPerformanceDB is fail.")
	}
	return db.Update(func(tx *bolt.Tx) error {
		b := tx.Bucket([]byte(table))
		if b == nil {
			logger.Error("未获取到表 ", table)
			return fmt.Errorf("未获取到表 %s", table)
		}
		return b.Delete([]byte(key))
	})
}

// PerformanceDeleteKeys 批量删除性能表中的一个或多个 key。
// 使用单个写事务提交，避免清理大量历史数据时每条记录都 fsync 一次，
// 导致磁盘 I/O 被打满、master 页面与接口请求变慢甚至卡死。
func PerformanceDeleteKeys(table string, keys []string) error {
	if len(keys) == 0 {
		return nil
	}
	db := OpenPerformanceDB()
	if db == nil {
		logger.Error("OpenPerformanceDB is fail.")
		return fmt.Errorf("OpenPerformanceDB is fail.")
	}
	return db.Update(func(tx *bolt.Tx) error {
		b := tx.Bucket([]byte(table))
		if b == nil {
			return fmt.Errorf("未获取到表 %s", table)
		}
		for _, key := range keys {
			if err := b.Delete([]byte(key)); err != nil {
				return err
			}
		}
		return nil
	})
}

// Set 写入 JSON 数据
func Set(table, key string, data interface{}) error {
	value, err := utils.Any2JsonB(data)
	if err != nil {
		return err
	}
	db := OpenDB()
	return db.Update(func(tx *bolt.Tx) error {
		b := tx.Bucket([]byte(table))
		if b == nil {
			return fmt.Errorf("未获取到表 %s", table)
		}
		return b.Put([]byte(key), value)
	})
}

// Get 读取 JSON 数据
func Get(table, key string, data interface{}) error {
	db := OpenDB()
	return db.View(func(tx *bolt.Tx) error {
		b := tx.Bucket([]byte(table))
		if b == nil {
			return nil
		}
		bt := b.Get([]byte(key))
		if len(bt) == 0 {
			return nil
		}
		return json.Unmarshal(bt, data)
	})
}
