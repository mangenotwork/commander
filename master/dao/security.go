package dao

import (
	"encoding/json"
	"strings"

	"github.com/boltdb/bolt"
	"github.com/mangenotwork/commander/common/entity"
)

// TABLE_Security 安全相关数据表：IP 白名单、登录失败锁定记录
const TABLE_Security = "security"

const (
	securityKeyWhitelist  = "whitelist"
	securityKeyLockPrefix = "lock:"
)

type DaoSecurity struct{}

// GetWhitelist 获取 IP/CIDR 白名单（为空表示不启用白名单）
func (dao *DaoSecurity) GetWhitelist() []string {
	data := make([]string, 0)
	db := OpenDB()
	_ = db.View(func(tx *bolt.Tx) error {
		b := tx.Bucket([]byte(TABLE_Security))
		if b == nil {
			return nil
		}
		buf := b.Get([]byte(securityKeyWhitelist))
		if len(buf) == 0 {
			return nil
		}
		return json.Unmarshal(buf, &data)
	})
	return data
}

// SetWhitelist 保存 IP/CIDR 白名单
func (dao *DaoSecurity) SetWhitelist(list []string) error {
	if list == nil {
		list = make([]string, 0)
	}
	return Set(TABLE_Security, securityKeyWhitelist, list)
}

// GetLock 获取某个 IP 的登录失败锁定记录，不存在返回 nil
func (dao *DaoSecurity) GetLock(ip string) *entity.LoginLock {
	var lock *entity.LoginLock
	db := OpenDB()
	_ = db.View(func(tx *bolt.Tx) error {
		b := tx.Bucket([]byte(TABLE_Security))
		if b == nil {
			return nil
		}
		buf := b.Get([]byte(securityKeyLockPrefix + ip))
		if len(buf) == 0 {
			return nil
		}
		return json.Unmarshal(buf, &lock)
	})
	return lock
}

// SetLock 保存登录失败锁定记录
func (dao *DaoSecurity) SetLock(lock *entity.LoginLock) error {
	return Set(TABLE_Security, securityKeyLockPrefix+lock.ClientIp, lock)
}

// DelLock 清除某个 IP 的锁定记录
func (dao *DaoSecurity) DelLock(ip string) error {
	return Delete(TABLE_Security, securityKeyLockPrefix+ip)
}

// LockList 读取全部锁定记录
func (dao *DaoSecurity) LockList() []*entity.LoginLock {
	data := make([]*entity.LoginLock, 0)
	db := OpenDB()
	_ = db.View(func(tx *bolt.Tx) error {
		b := tx.Bucket([]byte(TABLE_Security))
		if b == nil {
			return nil
		}
		c := b.Cursor()
		for k, v := c.First(); k != nil; k, v = c.Next() {
			if !strings.HasPrefix(string(k), securityKeyLockPrefix) {
				continue
			}
			var lock *entity.LoginLock
			if err := json.Unmarshal(v, &lock); err != nil || lock == nil {
				continue
			}
			data = append(data, lock)
		}
		return nil
	})
	return data
}

// CountLocked 统计当前仍处于锁定状态的 IP 数量
func (dao *DaoSecurity) CountLocked(now int64) int {
	n := 0
	for _, v := range dao.LockList() {
		if v.LockUntil > now {
			n++
		}
	}
	return n
}

// ClearExpiredLocks 清理已经过期的锁定记录，返回清理条数
func (dao *DaoSecurity) ClearExpiredLocks(now int64) int {
	n := 0
	for _, v := range dao.LockList() {
		if v.LockUntil > 0 && v.LockUntil <= now {
			if err := dao.DelLock(v.ClientIp); err == nil {
				n++
			}
		}
	}
	return n
}
