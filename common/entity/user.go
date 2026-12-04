package entity

// User 管理员账号（当前为单账号模式）
type User struct {
	Account            string
	Password           string // MD5(密码)
	IsWhite            string // 保留字段：历史版本用于表示是否启用白名单
	CreateTime         int64  // 账号创建时间（unix 秒）
	PasswordUpdateTime int64  // 最近一次修改密码时间（unix 秒），0 表示历史数据
	LastLoginTime      int64  // 最近一次登录成功时间（unix 秒）
}

// UserWhite 历史占位结构：登录白名单实际存储在 security 表
type UserWhite struct{}
