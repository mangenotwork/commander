package handler

import (
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/mangenotwork/commander/common/conf"
	"github.com/mangenotwork/commander/common/entity"
	"github.com/mangenotwork/commander/common/logger"
	"github.com/mangenotwork/commander/common/utils"
	"github.com/mangenotwork/commander/master/dao"

	"github.com/gin-gonic/gin"
)

// ==========================================================
// 登录安全相关公共方法：
//   - 客户端 IP 识别（支持可信代理头）
//   - IP 白名单匹配
//   - 密码过期判断
//   - 登录失败计数与锁定
//   - 安全审计写入
// ==========================================================

// securitySettings 当前生效的安全策略
func securitySettings() *entity.SecuritySettings {
	return conf.MasterSecurity()
}

// ClientIP 获取客户端 IP：
//   - 默认使用 TCP 直连地址，避免公网客户端伪造 X-Real-IP / X-Forwarded-For；
//   - 仅当直连地址是本机/内网，或在 security.trustedProxies 中时，才信任代理头
//     （适配 Nginx 反向代理、Docker 网络等场景）。
func ClientIP(c *gin.Context) string {
	remote := c.Request.RemoteAddr
	if host, _, err := net.SplitHostPort(remote); err == nil {
		remote = host
	}
	remote = strings.TrimSpace(remote)
	if remote == "" {
		return "0.0.0.0"
	}
	if trustProxyHeader(remote) {
		if xri := strings.TrimSpace(c.Request.Header.Get("X-Real-IP")); xri != "" {
			if ip := net.ParseIP(xri); ip != nil {
				return ip.String()
			}
		}
		if xff := c.Request.Header.Get("X-Forwarded-For"); xff != "" {
			parts := strings.Split(xff, ",")
			for i := len(parts) - 1; i >= 0; i-- {
				if ip := net.ParseIP(strings.TrimSpace(parts[i])); ip != nil {
					return ip.String()
				}
			}
		}
	}
	return remote
}

// trustProxyHeader 判断直连地址是否属于可信代理
func trustProxyHeader(remote string) bool {
	ip := net.ParseIP(remote)
	if ip == nil {
		return false
	}
	if ip.IsLoopback() || ip.IsPrivate() {
		return true
	}
	// 显式配置的可信代理
	for _, item := range securitySettings().TrustedProxies {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		if strings.Contains(item, "/") {
			_, cidr, err := net.ParseCIDR(item)
			if err == nil && cidr.Contains(ip) {
				return true
			}
			continue
		}
		if p := net.ParseIP(item); p != nil && p.Equal(ip) {
			return true
		}
	}
	return false
}

// WhitelistMatch IP/CIDR 是否命中白名单
func WhitelistMatch(list []string, ipStr string) bool {
	ip := net.ParseIP(strings.TrimSpace(ipStr))
	if ip == nil {
		return false
	}
	for _, item := range list {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		if strings.Contains(item, "/") {
			_, cidr, err := net.ParseCIDR(item)
			if err == nil && cidr.Contains(ip) {
				return true
			}
			continue
		}
		if p := net.ParseIP(item); p != nil && p.Equal(ip) {
			return true
		}
	}
	return false
}

// ValidWhitelistItem 校验 IP/CIDR 格式
func ValidWhitelistItem(item string) bool {
	item = strings.TrimSpace(item)
	if item == "" {
		return false
	}
	if strings.Contains(item, "/") {
		_, _, err := net.ParseCIDR(item)
		return err == nil
	}
	return net.ParseIP(item) != nil
}

// PasswordExpired 密码是否已过期（PasswordUpdateTime<=0 视为历史数据，不强制）
func PasswordExpired(user *entity.User) bool {
	if user == nil {
		return false
	}
	days := securitySettings().PasswordExpireDays
	if days <= 0 || user.PasswordUpdateTime <= 0 {
		return false
	}
	return time.Now().Unix() >= user.PasswordUpdateTime+int64(days)*86400
}

// PasswordExpireTime 密码过期时间（用于展示）
func PasswordExpireTime(user *entity.User) string {
	days := securitySettings().PasswordExpireDays
	if user == nil || user.PasswordUpdateTime <= 0 {
		return "-"
	}
	if days <= 0 {
		return "不限制"
	}
	return utils.Unix2Date(user.PasswordUpdateTime + int64(days)*86400)
}

// issueToken 签发登录令牌（同时写入 Cookie）
func issueToken(c *gin.Context, user *entity.User) {
	if user == nil {
		return
	}
	j := utils.NewJWT()
	j.AddClaims("account", user.Account)
	j.AddClaims("password", user.Password)
	token, err := j.Token()
	if err != nil {
		logger.Error("签发 token 失败: ", err)
		return
	}
	c.SetCookie("authenticate", token, 60*60*24*7, "/", "", false, true)
}

// SetOperator 把当前操作员账号写入 gin.Context，供审计中间件记录操作记录时使用
func SetOperator(c *gin.Context, account string) {
	if c == nil {
		return
	}
	c.Set("operator", strings.TrimSpace(account))
}

// CurrentOperator 获取当前请求的操作员账号
func CurrentOperator(c *gin.Context) string {
	if c == nil {
		return ""
	}
	v, ok := c.Get("operator")
	if !ok {
		return ""
	}
	account, _ := v.(string)
	return strings.TrimSpace(account)
}

// auditEvent 写入一条审计记录
func auditEvent(ip, account, typ, note, result, detail string) {
	if err := new(dao.DaoOperate).SetEvent(ip, account, typ, note, result, detail); err != nil {
		logger.Error("写入审计记录失败: ", err)
	}
}

// LoginLocked 该 IP 是否处于锁定状态
func LoginLocked(ip string) bool {
	if ip == "" {
		return false
	}
	lock := new(dao.DaoSecurity).GetLock(ip)
	if lock == nil {
		return false
	}
	return lock.LockUntil > 0 && time.Now().Unix() < lock.LockUntil
}

// ClearLoginLock 清除该 IP 的登录失败记录
func ClearLoginLock(ip string) {
	if ip == "" {
		return
	}
	if err := new(dao.DaoSecurity).DelLock(ip); err != nil {
		logger.Error("清除登录锁定失败: ", err)
	}
}

// RecordLoginFailure 记录一次登录失败，返回本次是否触发了锁定
func RecordLoginFailure(ip, account string) bool {
	s := securitySettings()
	now := time.Now().Unix()
	lock := new(dao.DaoSecurity).GetLock(ip)
	if lock == nil {
		lock = &entity.LoginLock{ClientIp: ip, FirstAt: now}
	}
	if lock.FirstAt <= 0 {
		lock.FirstAt = now
	}
	// 计数窗口已过（上一个锁定也已结束），重新开始计数
	if lock.LockUntil <= now && now-lock.FirstAt > int64(s.LockMinutes)*60 {
		lock.Count = 0
		lock.FirstAt = now
		lock.LockUntil = 0
	}
	lock.Count++
	locked := false
	if lock.Count >= s.LoginFailLimit {
		lock.LockUntil = now + int64(s.LockMinutes)*60
		locked = true
	}
	if err := new(dao.DaoSecurity).SetLock(lock); err != nil {
		logger.Error("保存登录失败记录失败: ", err)
	}
	return locked
}

// ==========================================================
// 安全相关页面与接口
// ==========================================================

// SecurityStatus 设置页使用的账号与安全状态
func SecurityStatus(c *gin.Context) {
	s := securitySettings()
	user, _ := new(dao.DaoUser).Get()
	wl := new(dao.DaoSecurity).GetWhitelist()
	lockedCount := new(dao.DaoSecurity).CountLocked(time.Now().Unix())

	account := ""
	updateTime := ""
	expireTime := "-"
	expired := false
	if user != nil {
		account = user.Account
		expired = PasswordExpired(user)
		if user.PasswordUpdateTime > 0 {
			updateTime = utils.Unix2Date(user.PasswordUpdateTime)
		}
		expireTime = PasswordExpireTime(user)
	}
	APIOutPut(c, 0, 1, gin.H{
		"account":              account,
		"password_expired":     expired,
		"password_update_time": updateTime,
		"password_expire_time": expireTime,
		"whitelist":            wl,
		"locked_count":         lockedCount,
		"security": gin.H{
			"passwordExpireDays": s.PasswordExpireDays,
			"loginFailLimit":     s.LoginFailLimit,
			"lockMinutes":        s.LockMinutes,
			"auditRetentionDays": s.AuditRetentionDays,
		},
	}, "")
}

// SecurityWhitelistList IP 白名单列表
func SecurityWhitelistList(c *gin.Context) {
	APIOutPut(c, 0, 1, new(dao.DaoSecurity).GetWhitelist(), "")
}

// SecurityWhitelistAdd 添加 IP/CIDR 白名单
func SecurityWhitelistAdd(c *gin.Context) {
	item := strings.TrimSpace(c.Request.PostFormValue("ip"))
	if !ValidWhitelistItem(item) {
		APIOutPut(c, 1, 0, "", "IP/CIDR 格式不正确")
		return
	}
	list := new(dao.DaoSecurity).GetWhitelist()
	for _, v := range list {
		if v == item {
			APIOutPut(c, 1, 0, "", "该白名单已存在")
			return
		}
	}
	list = append(list, item)
	if err := new(dao.DaoSecurity).SetWhitelist(list); err != nil {
		APIOutPut(c, 1, 0, "", "保存白名单失败: "+err.Error())
		return
	}
	auditEvent(ClientIP(c), CurrentOperator(c), entity.AuditTypeSecurity, entity.AuditWhitelistAdd,
		entity.AuditResultSuccess, item)
	APIOutPut(c, 0, 1, list, "已添加白名单")
}

// SecurityWhitelistRemove 删除 IP/CIDR 白名单
func SecurityWhitelistRemove(c *gin.Context) {
	item := strings.TrimSpace(c.Request.PostFormValue("ip"))
	if item == "" {
		APIOutPut(c, 1, 0, "", "参数 ip 不能为空")
		return
	}
	old := new(dao.DaoSecurity).GetWhitelist()
	next := make([]string, 0, len(old))
	found := false
	for _, v := range old {
		if v == item {
			found = true
			continue
		}
		next = append(next, v)
	}
	if !found {
		APIOutPut(c, 1, 0, "", "白名单中不存在该记录")
		return
	}
	if err := new(dao.DaoSecurity).SetWhitelist(next); err != nil {
		APIOutPut(c, 1, 0, "", "保存白名单失败: "+err.Error())
		return
	}
	auditEvent(ClientIP(c), CurrentOperator(c), entity.AuditTypeSecurity, entity.AuditWhitelistRemove,
		entity.AuditResultSuccess, item)
	APIOutPut(c, 0, 1, next, "已删除白名单")
}

// PGPassword 修改密码页面（密码过期后也会被跳转到这里）
func PGPassword(c *gin.Context) {
	renderPasswordPage(c, "")
}

func renderPasswordPage(c *gin.Context, errMsg string) {
	user, _ := new(dao.DaoUser).Get()
	expired := PasswordExpired(user)
	days := securitySettings().PasswordExpireDays
	c.HTML(http.StatusOK, "password.html", gin.H{
		"pgid":        utils.IDMd5(),
		"forced":      expired,
		"expire_days": days,
		"error":       errMsg,
	})
}

// ChangePassword 修改密码（校验旧密码、长度、两次输入；成功后重新签发令牌）
func ChangePassword(c *gin.Context) {
	ip := ClientIP(c)
	user, err := new(dao.DaoUser).Get()
	if err != nil || user == nil {
		c.HTML(http.StatusOK, "err.html", gin.H{"err": "未找到账号信息"})
		return
	}
	oldPassword := c.Request.PostFormValue("old_password")
	newPassword := c.Request.PostFormValue("new_password")
	confirmPassword := c.Request.PostFormValue("confirm_password")

	if len([]rune(newPassword)) < 8 {
		auditEvent(ip, user.Account, entity.AuditTypeSecurity, entity.AuditPasswordChanged,
			entity.AuditResultFail, "新密码长度不足 8 位")
		renderPasswordPage(c, "新密码长度至少 8 位")
		return
	}
	if newPassword != confirmPassword {
		auditEvent(ip, user.Account, entity.AuditTypeSecurity, entity.AuditPasswordChanged,
			entity.AuditResultFail, "两次输入的新密码不一致")
		renderPasswordPage(c, "两次输入的新密码不一致")
		return
	}
	if utils.MD5String(oldPassword) != user.Password {
		auditEvent(ip, user.Account, entity.AuditTypeSecurity, entity.AuditPasswordChanged,
			entity.AuditResultFail, "当前密码不正确")
		renderPasswordPage(c, "当前密码不正确")
		return
	}
	if utils.MD5String(newPassword) == user.Password {
		renderPasswordPage(c, "新密码不能与当前密码相同")
		return
	}

	user.Password = utils.MD5String(newPassword)
	user.PasswordUpdateTime = time.Now().Unix()
	if err := new(dao.DaoUser).Set(user); err != nil {
		logger.Error("保存新密码失败: ", err)
		renderPasswordPage(c, "保存新密码失败")
		return
	}
	auditEvent(ip, user.Account, entity.AuditTypeSecurity, entity.AuditPasswordChanged,
		entity.AuditResultSuccess, "")
	issueToken(c, user)
	c.Redirect(http.StatusFound, "/home")
}
