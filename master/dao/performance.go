package dao

import (
	"bytes"
	"encoding/json"
	"fmt"
	"time"

	"github.com/mangenotwork/commander/common/entity"
	"github.com/mangenotwork/commander/common/logger"
	"github.com/mangenotwork/commander/common/utils"

	"github.com/boltdb/bolt"
)

var PerformanceBucketName = "Performance_%s"

type DaoPerformance struct {
}

// SetPerformance 保存性能采集数据
func (*DaoPerformance) SetPerformance(slave string, value *entity.SlavePerformance) error {
	db := OpenPerformanceDB()
	var err error
	return db.Update(func(tx *bolt.Tx) error {
		bkName := fmt.Sprintf(PerformanceBucketName, slave)
		b := tx.Bucket([]byte(bkName))
		//logger.Info("SetPerformance b = ", b)
		if b == nil {
			b, err = tx.CreateBucket([]byte(bkName))
			if err != nil {
				logger.Info("create the bucket [%s] failed! %v\n", bkName, err)
				return err
			}
		}
		if b != nil {
			timeStamp := utils.NowTimeStr()
			value.TimeStamp = timeStamp
			valueB, valueErr := utils.Any2JsonB(value)
			if valueErr != nil {
				logger.Info("put the data of new block into Dbfailed! %v\n", valueErr)
				return valueErr
			}
			return b.Put([]byte(timeStamp), valueB)
		}
		return nil
	})
}

func (dao *DaoPerformance) Del(slave string, key string) error {
	bkName := fmt.Sprintf(PerformanceBucketName, slave)
	logger.Info("DaoPerformance del bkName = ", bkName)
	logger.Info("DaoPerformance del key = ", key)
	return PerformanceDelete(bkName, key)
}

// DelKeys 批量删除性能数据（单事务提交，供历史数据清理使用）
func (dao *DaoPerformance) DelKeys(slave string, keys []string) error {
	if len(keys) == 0 {
		return nil
	}
	bkName := fmt.Sprintf(PerformanceBucketName, slave)
	return PerformanceDeleteKeys(bkName, keys)
}

// DeleteAll 删除某个 slave 的整个性能数据 bucket（删除服务器时清理）
func (dao *DaoPerformance) DeleteAll(slave string) error {
	db := OpenPerformanceDB()
	bkName := fmt.Sprintf(PerformanceBucketName, slave)
	return db.Update(func(tx *bolt.Tx) error {
		if tx.Bucket([]byte(bkName)) == nil {
			return nil
		}
		return tx.DeleteBucket([]byte(bkName))
	})
}

// GetPerformanceMinute 指定时间段获取
func (*DaoPerformance) GetPerformanceMinute(slave string) (map[string]*entity.SlavePerformance, error) {
	data := make(map[string]*entity.SlavePerformance)
	db := OpenPerformanceDB()
	err := db.View(func(tx *bolt.Tx) error {
		// Assume our events bucket exists and has RFC3339 encoded time keys.
		bkName := fmt.Sprintf(PerformanceBucketName, slave)
		b := tx.Bucket([]byte(bkName))
		if b == nil {
			// 只读事务中不能创建 bucket，没有数据直接返回空结果
			return nil
		}

		if b != nil {
			c := b.Cursor()
			if c == nil {
				logger.Errorf("c is null")
			}
			// Our time range spans the 90's decade.
			nowTime := time.Now()
			//getTime := nowTime.AddDate(0, months, days)             //年，月，日   获取一个月前的时间
			minTime := utils.Unix2Date(nowTime.Unix() - 5*60) //获取的时间的格式
			maxTime := nowTime.Format("2006-01-02 15:04:05")  //获取的时间的格式
			min := []byte(minTime)
			max := []byte(maxTime)
			// Iterate over the 90's.
			for k, v := c.Seek(min); k != nil && bytes.Compare(k, max) <= 0; k, v = c.Next() {
				key := string(k)
				pref := &entity.SlavePerformance{}
				err := json.Unmarshal(v, &pref)
				if err != nil {
					logger.Error(err)
					continue
				}
				data[key] = pref
			}
		}
		return nil
	})
	return data, err
}

// GetPerformanceMinuteSection 指定时间段获取
func (*DaoPerformance) GetPerformanceMinuteSection(slave, minTime, maxTime string) (map[string]*entity.SlavePerformance, error) {
	data := make(map[string]*entity.SlavePerformance)
	db := OpenPerformanceDB()

	if db == nil {
		logger.Errorf("db 为空")
	}

	err := db.View(func(tx *bolt.Tx) error {
		// Assume our events bucket exists and has RFC3339 encoded time keys.
		bkName := fmt.Sprintf(PerformanceBucketName, slave)

		b := tx.Bucket([]byte(bkName))
		if b == nil {
			// 只读事务中不能创建 bucket，没有数据直接返回空结果
			return nil
		}

		if b != nil {
			c := b.Cursor()
			// Our time range spans the 90's decade.
			min := []byte(minTime)
			max := []byte(maxTime)
			// Iterate over the 90's.
			for k, v := c.Seek(min); k != nil && bytes.Compare(k, max) <= 0; k, v = c.Next() {
				key := string(k)
				pref := &entity.SlavePerformance{}
				err := json.Unmarshal(v, &pref)
				if err != nil {
					logger.Error(err)
					continue
				}
				data[key] = pref
			}
		}

		return nil
	})
	return data, err
}

// GetPerformanceKeysSection 读取指定时间段内的 key 列表。
// 清理历史数据时只关心 key，不需要反序列化 value，避免大量 JSON 解析拖慢清理任务。
func (*DaoPerformance) GetPerformanceKeysSection(slave, minTime, maxTime string) ([]string, error) {
	keys := make([]string, 0)
	db := OpenPerformanceDB()
	err := db.View(func(tx *bolt.Tx) error {
		bkName := fmt.Sprintf(PerformanceBucketName, slave)
		b := tx.Bucket([]byte(bkName))
		if b == nil {
			return nil
		}
		c := b.Cursor()
		min := []byte(minTime)
		max := []byte(maxTime)
		for k, _ := c.Seek(min); k != nil && bytes.Compare(k, max) <= 0; k, _ = c.Next() {
			keys = append(keys, string(k))
		}
		return nil
	})
	return keys, err
}

// GetNowPerformance 获取最近一条有效的性能数据。
//
// 注意：不能从 min 开始正向查找到第一条就返回，那是 24 小时内“最旧”的一条，
// 页面会一直显示旧数据（历史脏数据 CPU/MEM 为空时就会一直显示 0）。
// 这里改为从最新记录向前回溯，跳过没有 CPU/内存字段的脏记录。
func (*DaoPerformance) GetNowPerformance(slave string) (*entity.SlavePerformance, error) {
	data := &entity.SlavePerformance{}
	db := OpenPerformanceDB()
	nowTime := time.Now()
	min := []byte(nowTime.AddDate(0, 0, -1).Format("2006-01-02 15:04:05"))
	max := []byte(nowTime.Format("2006-01-02 15:04:05"))
	var err error
	err = db.View(func(tx *bolt.Tx) error {
		bkName := fmt.Sprintf(PerformanceBucketName, slave)
		b := tx.Bucket([]byte(bkName))
		if b == nil {
			// 只读事务中不能创建 bucket，没有数据直接返回空结果
			return nil
		}
		c := b.Cursor()

		// 定位到 <= max 的最后一条记录
		k, v := c.Seek(max)
		if k == nil {
			k, v = c.Last()
		} else if bytes.Compare(k, max) > 0 {
			k, v = c.Prev()
		}

		// 从最新向前回溯最近的有效记录；限制扫描条数，避免全是脏数据时
		// 每次页面请求都扫描完整个 24 小时的数据。
		const maxScan = 1000
		for i := 0; k != nil && i < maxScan; i++ {
			if bytes.Compare(k, min) < 0 {
				break
			}
			pref := &entity.SlavePerformance{}
			if err := json.Unmarshal(v, pref); err != nil {
				logger.Error(err)
			} else if performanceHasUsefulData(pref) {
				data = pref
				return nil
			}
			k, v = c.Prev()
		}
		return nil
	})
	return data, err
}

// performanceHasUsefulData 判断一条性能记录是否包含可用于页面展示的数据
func performanceHasUsefulData(p *entity.SlavePerformance) bool {
	if p == nil {
		return false
	}
	if p.CPU != nil {
		return true
	}
	return p.MEM != nil && p.MEM.MemTotal > 0
}
