package cron

import (
	"time"

	"github.com/mangenotwork/commander/common/logger"
	"github.com/mangenotwork/commander/common/utils"
	"github.com/mangenotwork/commander/master/dao"
)

// 由于BoltDB的设计使然，即使明明已删除了最旧的日志条目，BoltDB在磁盘上使用的空间也不会缩小。相反，
// 所有用于存储已删除数据的页面（文件中的4kb段）而是都被标记为“空闲”，并重新用于后续的写入。
// BoltDB在一种名为“空闲链表”（freelist）的结构中跟踪这些空闲页面。通常，写入延迟并不受更新空闲链表所需的时间的显著影响

// ClearPerformance 清理旧的 performance 数据
//
// 注意：这里必须批量删除（单事务删除多条），不能每删除一条就开一次写事务。
// 否则历史数据多时会产生几十万/上百万次 fsync，把磁盘 I/O 打满，表现为
// master 页面和所有接口一起变慢、一直转圈。
func ClearPerformance() {
	for {
		time.Sleep(100 * time.Second)
		// 集群模式下仅 Leader 执行写型清理任务，Follower 跳过
		if !dao.CanWriteLocal() {
			continue
		}
		logger.Info("开始清理旧的 performance 数据 ")
		// 按梯度清理
		logger.Info("清理 一年前的数据 每天保留一条")
		Level1()
		time.Sleep(10 * time.Second)

		logger.Info("清理 180天前到365天前的数据 每3小时保留1条")
		Level2()
		time.Sleep(10 * time.Second)

		logger.Info("清理 90天前到180天前的数据 每小时保留1条")
		Level3()
		time.Sleep(10 * time.Second)

		logger.Info("清理 30天前到90天前的数据 每10分钟保留1条")
		Level4()
		time.Sleep(10 * time.Second)

		logger.Info("清理 1天前到30天前 每分钟保留1条")
		Level5()
		time.Sleep(240 * time.Hour)
	}

}

// cleanupPerformanceRange 清理指定时间段内的性能数据。
// keepPer > 0 时按 key 前 keepPer 个字符分组，每组保留 1 条（例如 keepPer=16 表示每分钟保留 1 条）；
// keepPer <= 0 时整个时间段只保留 1 条。
func cleanupPerformanceRange(slave, minTime, maxTime string, keepPer int) {
	keys, err := new(dao.DaoPerformance).GetPerformanceKeysSection(slave, minTime, maxTime)
	if err != nil {
		logger.Error("读取性能数据失败: ", err)
		return
	}
	if len(keys) <= 1 {
		return
	}

	delKeys := make([]string, 0, len(keys)-1)
	if keepPer <= 0 {
		// keys 按时间升序排列，保留最早的一条
		delKeys = append(delKeys, keys[1:]...)
	} else {
		groups := make(map[string][]string)
		for _, k := range keys {
			prefix := k
			if keepPer < len(k) {
				prefix = k[:keepPer]
			}
			groups[prefix] = append(groups[prefix], k)
		}
		for _, group := range groups {
			if len(group) > 1 {
				delKeys = append(delKeys, group[1:]...)
			}
		}
	}
	if len(delKeys) == 0 {
		return
	}
	if err := new(dao.DaoPerformance).DelKeys(slave, delKeys); err != nil {
		logger.Error("清理性能数据失败: ", err)
		return
	}
	logger.Info("清理性能数据 ", slave, " [", minTime, " ~ ", maxTime, "]: 删除 ", len(delKeys), " 条")
}

// Level1 一年前的数据 每天保留一条
func Level1() {
	data, _ := new(dao.DaoSlave).GetALL()
	for _, slave := range data {
		max := 500
		min := 365
		for max > min {
			cleanupPerformanceRange(slave.Slave,
				utils.Unix2Date(utils.DayAgo(max)),
				utils.Unix2Date(utils.DayAgo(max-1)), 0)
			max--
		}
	}
}

// Level2 180天前到365天前的数据 每3小时保留1条
func Level2() {
	data, _ := new(dao.DaoSlave).GetALL()
	for _, slave := range data {
		max := 365 * 24
		min := 180 * 24
		for max > min {
			cleanupPerformanceRange(slave.Slave,
				utils.Unix2Date(utils.HourAgo(max)),
				utils.Unix2Date(utils.HourAgo(max-3)), 0)
			max -= 3
		}
	}
}

// Level3 90天前到180天前的数据 每小时保留1条
func Level3() {
	data, _ := new(dao.DaoSlave).GetALL()
	for _, slave := range data {
		max := 180 * 24
		min := 90 * 24
		for max > min {
			cleanupPerformanceRange(slave.Slave,
				utils.Unix2Date(utils.HourAgo(max)),
				utils.Unix2Date(utils.HourAgo(max-1)), 0)
			max--
		}
	}
}

// Level4 30天前到90天前的数据 每10分钟保留1条
func Level4() {
	data, _ := new(dao.DaoSlave).GetALL()
	for _, slave := range data {
		max := 90 * 24
		min := 30 * 24
		// 按小时读取、按 10 分钟分组保留一条，减少写事务次数
		for max > min {
			cleanupPerformanceRange(slave.Slave,
				utils.Unix2Date(utils.HourAgo(max)),
				utils.Unix2Date(utils.HourAgo(max-1)), 15)
			max--
		}
	}
}

// Level5 30天前到1天前 每分钟保留1条
func Level5() {
	logger.Info("7天前到30天前 每分钟保留1条")
	data, _ := new(dao.DaoSlave).GetALL()
	for _, slave := range data {
		max := 30 * 24 * 60
		min := 1 * 24 * 60
		// 按小时批量处理，每分钟保留最早的一条，避免每分钟一次写事务
		for max > min {
			cleanupPerformanceRange(slave.Slave,
				utils.Unix2Date(utils.MinuteAgo(max)),
				utils.Unix2Date(utils.MinuteAgo(max-60)), 16)
			max -= 60
		}
	}
}
