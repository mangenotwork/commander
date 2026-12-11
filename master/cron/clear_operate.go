package cron

import (
	"fmt"
	"time"

	"github.com/mangenotwork/commander/common/conf"
	"github.com/mangenotwork/commander/common/entity"
	"github.com/mangenotwork/commander/common/logger"
	"github.com/mangenotwork/commander/master/dao"
)

// ClearOperate 定时清理：
//   - 超过 auditRetentionDays 天的审计记录；
//   - 已经过期的登录锁定记录。
//
// 审计日志保留天数来自 configs.yaml 的 security.auditRetentionDays。
func ClearOperate() {
	for {
		// 集群模式下仅 Leader 执行写型清理任务，Follower 跳过
		if !dao.CanWriteLocal() {
			time.Sleep(6 * time.Hour)
			continue
		}
		days := conf.MasterSecurity().AuditRetentionDays
		if days > 0 {
			n := new(dao.DaoOperate).Cleanup(days)
			if n > 0 {
				logger.Info("清理过期审计记录: ", n, " 条（保留 ", days, " 天）")
				_ = new(dao.DaoOperate).SetEvent("127.0.0.1", "system", entity.AuditTypeSecurity,
					entity.AuditAuditCleanup, entity.AuditResultSuccess,
					fmt.Sprintf("清理 %d 条过期记录（保留 %d 天）", n, days))
			}
		}

		now := time.Now().Unix()
		if n := new(dao.DaoSecurity).ClearExpiredLocks(now); n > 0 {
			logger.Info("清理过期登录锁定记录: ", n, " 条")
		}

		time.Sleep(6 * time.Hour)
	}
}
