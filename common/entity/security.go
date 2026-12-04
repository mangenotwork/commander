package entity

// SecuritySettings master 安全策略（来自 configs.yaml 的 security 段）
type SecuritySettings struct {
	PasswordExpireDays int      // 密码有效期（天），<=0 表示不强制轮换
	LoginFailLimit     int      // 连续登录失败次数阈值
	LockMinutes        int      // 达到阈值后锁定 IP 的分钟数
	AuditRetentionDays int      // 审计记录保留天数
	TrustedProxies     []string // 可信代理 IP/CIDR（为空时仅信任本机/内网直连的代理头）
}

// LoginLock 登录失败锁定记录（持久化在 security 表）
type LoginLock struct {
	ClientIp  string
	Count     int   // 当前失败次数
	FirstAt   int64 // 本轮计数开始时间（unix 秒）
	LockUntil int64 // 解锁时间（unix 秒），0 表示未锁定
}

// 审计记录类型
const (
	AuditTypeSecurity = "security" // 安全事件
	AuditTypeOperate  = "operate"  // 业务操作
)

// 审计记录结果
const (
	AuditResultSuccess = "success"
	AuditResultFail    = "fail"
)

// 常见安全事件名称
const (
	AuditLoginSuccess      = "登录成功"
	AuditLoginFailed       = "登录失败"
	AuditLoginLocked       = "登录失败次数过多，已锁定 IP"
	AuditLoginDenied       = "登录被拒：IP 不在白名单"
	AuditLoginLockedDenied = "登录被拒：IP 已被锁定"
	AuditPasswordChanged   = "修改密码"
	AuditWhitelistAdd      = "添加 IP 白名单"
	AuditWhitelistRemove   = "删除 IP 白名单"
	AuditAuditExport       = "导出审计记录"
	AuditAuditDelete       = "删除审计记录"
	AuditAuditCleanup      = "清理过期审计记录"
)
