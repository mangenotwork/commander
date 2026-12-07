package handler

import (
	"fmt"
	"net"
	"net/http"
	"sort"
	"strings"

	"github.com/mangenotwork/commander/common/entity"
	"github.com/mangenotwork/commander/common/logger"
	"github.com/mangenotwork/commander/common/protocol"
	"github.com/mangenotwork/commander/common/utils"
	"github.com/mangenotwork/commander/master/dao"

	"github.com/gin-gonic/gin"
)

var PageId = utils.IDMd5()

func PGIndex(c *gin.Context) {
	// slave数量
	_, slaveKey := new(dao.DaoSlave).GetALL()
	slaveOnline := protocol.AllUdpClient.GetAllKey()
	// project数量
	_, executableNum := new(dao.DaoProjectExecutable).GetALL()
	_, dockerNum := new(dao.DaoProjectDocker).GetALL()
	// 警报数量
	_, alarm := new(dao.DaoMonitorRule).GetAlarmALL()
	// 网关数量
	_, gateway := new(dao.DaoGateway).GetALL()
	// 可执行文件数量
	_, executable := new(dao.DaoExecutable).GetALL()
	c.HTML(http.StatusOK, "index.html", gin.H{
		"pgid":       utils.IDMd5(),
		"nav":        "home",
		"slave":      fmt.Sprintf("%d/%d", len(slaveOnline), len(slaveKey)),
		"project":    len(executableNum) + len(dockerNum),
		"alarm":      len(alarm),
		"gateway":    len(gateway),
		"executable": len(executable),
	})
}

func PGLogin(c *gin.Context) {
	token, _ := c.Cookie("authenticate")
	if token != "" {
		j := utils.NewJWT()
		err := j.ParseToken(token)
		if err == nil {
			account := j.GetString("account")
			password := j.GetString("password")
			user, err := new(dao.DaoUser).Get()
			if err == nil && account == user.Account && password == user.Password {
				if PasswordExpired(user) {
					c.Redirect(http.StatusFound, "/password")
					return
				}
				c.Redirect(http.StatusFound, "/home")
				return
			}
		}
	}
	user, _ := new(dao.DaoUser).Get()
	if user == nil || user.Account == "" {
		c.HTML(http.StatusOK, "register.html", gin.H{
			"pgid": PageId,
		})
		return
	}
	c.HTML(http.StatusOK, "login.html", gin.H{
		"pgid": PageId,
	})
	return
}
func Register(c *gin.Context) {
	account := strings.TrimSpace(c.Request.PostFormValue("account"))
	password := c.Request.PostFormValue("password")
	confirm := c.Request.PostFormValue("confirm_password")
	ip := ClientIP(c)

	if account == "" || password == "" || len([]rune(password)) < 8 {
		c.HTML(http.StatusOK, "err.html", gin.H{
			"err": "账号/密码不能为空，且密码长度至少 8 位",
		})
		return
	}
	if confirm != "" && confirm != password {
		c.HTML(http.StatusOK, "err.html", gin.H{
			"err": "两次输入的密码不一致",
		})
		return
	}

	user, err := new(dao.DaoUser).Get()
	if err == nil && user != nil && user.Account != "" {
		c.HTML(http.StatusOK, "err.html", gin.H{
			"err": "已存在账号，无法重复创建",
		})
		return
	}

	now := utils.NowUnix()
	if err := new(dao.DaoUser).Set(&entity.User{
		Account:            account,
		Password:           utils.MD5String(password),
		CreateTime:         now,
		PasswordUpdateTime: now,
	}); err != nil {
		c.HTML(http.StatusOK, "err.html", gin.H{
			"err": "创建账号失败：" + err.Error(),
		})
		return
	}
	auditEvent(ip, account, entity.AuditTypeSecurity, "创建初始账号", entity.AuditResultSuccess, "")
	c.Redirect(http.StatusFound, "/")
	return
}

func Login(c *gin.Context) {
	account := strings.TrimSpace(c.Request.PostFormValue("account"))
	password := c.Request.PostFormValue("password")
	ip := ClientIP(c)
	s := securitySettings()

	if account == "" || password == "" {
		c.HTML(http.StatusOK, "err.html", gin.H{
			"err": "账号密码为空!",
		})
		return
	}

	// 1. IP 白名单：启用后仅白名单内的 IP 允许登录
	whitelist := new(dao.DaoSecurity).GetWhitelist()
	whitelisted := WhitelistMatch(whitelist, ip)
	if len(whitelist) > 0 && !whitelisted {
		auditEvent(ip, account, entity.AuditTypeSecurity, entity.AuditLoginDenied, entity.AuditResultFail, "")
		c.HTML(http.StatusOK, "err.html", gin.H{
			"err": "当前 IP（" + ip + "）不在登录白名单，禁止登录",
		})
		return
	}

	// 2. 暴力破解锁定（白名单 IP 豁免）
	if !whitelisted && LoginLocked(ip) {
		auditEvent(ip, account, entity.AuditTypeSecurity, entity.AuditLoginLockedDenied, entity.AuditResultFail, "")
		c.HTML(http.StatusOK, "err.html", gin.H{
			"err": fmt.Sprintf("该 IP 登录失败次数过多，已被锁定，请 %d 分钟后再试", s.LockMinutes),
		})
		return
	}

	// 3. 校验账号密码
	user, err := new(dao.DaoUser).Get()
	if err == nil && user != nil && account == user.Account && utils.MD5String(password) == user.Password {
		now := utils.NowUnix()
		// 历史数据没有密码修改时间：视为本次开始计算轮换周期
		if user.PasswordUpdateTime <= 0 {
			user.PasswordUpdateTime = now
		}
		user.LastLoginTime = now
		if err := new(dao.DaoUser).Set(user); err != nil {
			logger.Error("更新登录信息失败: ", err)
		}
		ClearLoginLock(ip)
		auditEvent(ip, account, entity.AuditTypeSecurity, entity.AuditLoginSuccess, entity.AuditResultSuccess, "")
		issueToken(c, user)
		if PasswordExpired(user) {
			c.Redirect(http.StatusFound, "/password")
			return
		}
		c.Redirect(http.StatusFound, "/home")
		return
	}

	// 4. 登录失败：白名单 IP 不计数；其它 IP 累计失败次数，达到阈值即锁定
	if !whitelisted {
		if RecordLoginFailure(ip, account) {
			auditEvent(ip, account, entity.AuditTypeSecurity, entity.AuditLoginLocked, entity.AuditResultFail, "")
			c.HTML(http.StatusOK, "err.html", gin.H{
				"err": fmt.Sprintf("登录失败次数过多，该 IP 已被锁定 %d 分钟", s.LockMinutes),
			})
			return
		}
	}
	auditEvent(ip, account, entity.AuditTypeSecurity, entity.AuditLoginFailed, entity.AuditResultFail, "")
	c.HTML(http.StatusOK, "err.html", gin.H{
		"err": fmt.Sprintf("账号或密码错误（连续失败 %d 次将锁定 IP）", s.LoginFailLimit),
	})
	return
}
func ClearToken(c *gin.Context) {
	c.SetCookie("authenticate", "", 60*60*24*7, "/", "", false, true)
	c.Redirect(http.StatusFound, "/")
}

// GetIP 获取ip
// - X-Real-IP：只包含客户端机器的一个IP，如果为空，某些代理服务器（如Nginx）会填充此header。
// - X-Forwarded-For：一系列的IP地址列表，以,分隔，每个经过的代理服务器都会添加一个IP。
// - RemoteAddr：包含客户端的真实IP地址。 这是Web服务器从其接收连接并将响应发送到的实际物理IP地址。 但是，如果客户端通过代理连接，它将提供代理的IP地址。
//
// RemoteAddr是最可靠的，但是如果客户端位于代理之后或使用负载平衡器或反向代理服务器时，它将永远不会提供正确的IP地址，因此顺序是先是X-REAL-IP，
// 然后是X-FORWARDED-FOR，然后是 RemoteAddr。 请注意，恶意用户可以创建伪造的X-REAL-IP和X-FORWARDED-FOR标头。
func GetIP(r *http.Request) (ip string) {
	for _, ip := range strings.Split(r.Header.Get("X-Forward-For"), ",") {
		if net.ParseIP(ip) != nil {
			return ip
		}
	}
	if ip = r.Header.Get("X-Real-IP"); net.ParseIP(ip) != nil {
		return ip
	}
	if ip, _, err := net.SplitHostPort(r.RemoteAddr); err == nil {
		if net.ParseIP(ip) != nil {
			return ip
		}
	}
	return "0.0.0.0"
}

// OutSlaveList 输出slave列表
type OutSlaveList struct {
	Slave       string `json:"slave"`
	Online      string `json:"online"`
	OnlineValue string `json:"online_value"`
}

func PGDockerManage(c *gin.Context) {
	slave := c.Param("slave")
	msg := ""
	onlineMap := make(map[string]struct{})
	online := protocol.AllUdpClient.GetAllKey()
	for _, v := range online {
		onlineMap[v] = struct{}{}
		if slave == "0" {
			slave = v
		}
	}
	_, ok := onlineMap[slave]
	if !ok && len(online) > 0 {
		msg = " 已经离线。"
		//slave = online[0]
	}
	c.HTML(http.StatusOK, "docker_manage.html", gin.H{
		"pgid":  PageId,
		"Slave": slave,
		"Msg":   msg,
		"nav":   "docker_manage",
	})
}

func PGSlaveSelect(c *gin.Context) {
	data := make([]*OutSlaveList, 0)
	_, keys := new(dao.DaoSlave).GetALL()
	onlineMap := make(map[string]struct{})
	online := protocol.AllUdpClient.GetAllKey()
	for _, v := range online {
		onlineMap[v] = struct{}{}
	}
	for _, v := range keys {
		out := &OutSlaveList{
			Slave: v,
		}
		_, ok := onlineMap[v]
		if ok {
			out.Online = v + "[在线]"
			out.OnlineValue = "在线"
		} else {
			out.Online = v + "[离线]"
			out.OnlineValue = "离线"
		}
		data = append(data, out)
	}
	sort.Slice(data, func(i, j int) bool {
		return data[i].OnlineValue < data[j].OnlineValue
	})
	APIOutPut(c, 0, 0, data, "")
}

func PGContainerLog(c *gin.Context) {
	slave := c.Query("slave")
	ContainerId := c.Query("container")
	logger.Infof("slave = ", slave)
	logger.Infof("ContainerId = ", ContainerId)
	c.HTML(http.StatusOK, "container_log.html", gin.H{
		"pgid":         PageId,
		"slave":        slave,
		"container_id": ContainerId,
		"nav":          "docker_manage",
	})
}

func PGExecutableLog(c *gin.Context) {
	slave := c.Query("slave")
	TaskId := c.Query("task_id")
	logger.Infof("slave = ", slave)
	logger.Infof("TaskId = ", TaskId)
	c.HTML(http.StatusOK, "executable_log.html", gin.H{
		"pgid":    PageId,
		"slave":   slave,
		"task_id": TaskId,
		"nav":     "executable",
	})
}

func PGCache(c *gin.Context) {
	c.HTML(http.StatusOK, "cache.html", gin.H{
		"pgid": PageId,
		"nav":  "cache",
	})
}

func PGContainerMonitor(c *gin.Context) {
	slave := c.Query("slave")
	ContainerId := c.Query("container")
	c.HTML(http.StatusOK, "container_monitor.html", gin.H{
		"pgid":         PageId,
		"slave":        slave,
		"container_id": ContainerId,
		"nav":          "docker_manage",
	})
}

func PGSlave(c *gin.Context) {
	slave := c.Param("slave")
	msg := ""
	onlineMap := make(map[string]struct{})
	online := protocol.AllUdpClient.GetAllKey()
	for _, v := range online {
		onlineMap[v] = struct{}{}
		if slave == "0" {
			slave = v
		}
	}
	_, ok := onlineMap[slave]
	if !ok && len(online) > 0 {
		msg = " 已经离线。"
		//slave = online[0]
	}
	// 获取最近的 性能
	// 获取当前 cpu 和 内存使用情况
	cpuRate := "0"
	memRate := "0"
	diskRate := "0"
	p, err := new(dao.DaoPerformance).GetNowPerformance(slave)
	if err == nil && p != nil {
		if p.CPU != nil {
			cpuRate = utils.StringValue(int(p.CPU.UseRate))
		}
		if p.MEM != nil {
			performanceMEM := int(float64(p.MEM.MemUsed) / float64(p.MEM.MemTotal) * 100)
			memRate = utils.StringValue(performanceMEM)
		}
		if p.Disk != nil {
			//allD := 0
			var useD float32 = 0
			for _, d := range p.Disk {
				//logger.Info(d.DistUse.Total, d.DistUse.Rate)
				//allD += utils.Num2Int(d.DistTotalMB)
				useD += d.DistUse.Rate
			}
			performanceDisk := int(useD / float32(len(p.Disk)))
			diskRate = utils.StringValue(performanceDisk)
		}
	}
	c.HTML(http.StatusOK, "slave.html", gin.H{
		"pgid":     PageId,
		"slave":    slave,
		"nav":      "slave",
		"Msg":      msg,
		"cpuRate":  cpuRate,
		"memRate":  memRate,
		"diskRate": diskRate,
	})
}

func PGSlaveProcess(c *gin.Context) {
	slave := c.Param("slave")
	msg := ""
	onlineMap := make(map[string]struct{})
	online := protocol.AllUdpClient.GetAllKey()
	for _, v := range online {
		onlineMap[v] = struct{}{}
	}
	_, ok := onlineMap[slave]
	if !ok && len(online) > 0 {
		msg = " 已经离线。"
		//slave = online[0]
	}
	c.HTML(http.StatusOK, "process.html", gin.H{
		"pgid":  PageId,
		"slave": slave,
		"nav":   "slave",
		"Msg":   msg,
	})
}

func PGSlaveEnv(c *gin.Context) {
	slave := c.Param("slave")
	msg := ""
	onlineMap := make(map[string]struct{})
	online := protocol.AllUdpClient.GetAllKey()
	for _, v := range online {
		onlineMap[v] = struct{}{}
	}
	_, ok := onlineMap[slave]
	if !ok && len(online) > 0 {
		msg = " 已经离线。"
		//slave = online[0]
	}
	c.HTML(http.StatusOK, "environment_variable.html", gin.H{
		"pgid":  PageId,
		"slave": slave,
		"nav":   "slave",
		"Msg":   msg,
	})
}

func PGSlavePort(c *gin.Context) {
	slave := c.Param("slave")
	msg := ""
	onlineMap := make(map[string]struct{})
	online := protocol.AllUdpClient.GetAllKey()
	for _, v := range online {
		onlineMap[v] = struct{}{}
	}
	_, ok := onlineMap[slave]
	if !ok && len(online) > 0 {
		msg = " 已经离线。"
		//slave = online[0]
	}
	c.HTML(http.StatusOK, "port.html", gin.H{
		"pgid":  PageId,
		"slave": slave,
		"nav":   "slave",
		"Msg":   msg,
	})
}

func PGExecutableManage(c *gin.Context) {
	c.HTML(http.StatusOK, "executable.html", gin.H{
		"pgid": PageId,
		"nav":  "executable",
	})
}

func PGProjectManage(c *gin.Context) {
	c.HTML(http.StatusOK, "project.html", gin.H{
		"pgid": PageId,
		"nav":  "project",
	})
}

func PGProjectContainer(c *gin.Context) {
	project := c.Param("project")
	logger.Infof("project = ", project)
	c.HTML(http.StatusOK, "project_container.html", gin.H{
		"pgid":    PageId,
		"project": project,
		"nav":     "project",
	})
}

func PGProjectExecutable(c *gin.Context) {
	project := c.Param("project")
	logger.Infof("project = ", project)
	c.HTML(http.StatusOK, "project_executable.html", gin.H{
		"pgid":    PageId,
		"project": project,
		"nav":     "project",
	})
}

func PGTaskPage(c *gin.Context) {
	c.HTML(http.StatusOK, "task.html", gin.H{
		"pgid": PageId,
		"nav":  "task",
	})
}

func PGGateway(c *gin.Context) {
	c.HTML(http.StatusOK, "gateway.html", gin.H{
		"pgid": PageId,
		"nav":  "project",
	})
}

func PGMonitor(c *gin.Context) {
	c.HTML(http.StatusOK, "monitor.html", gin.H{
		"pgid": PageId,
		"nav":  "monitor",
	})
}

func MonitorSlave(c *gin.Context) {
	slave := c.Param("slave")
	c.HTML(http.StatusOK, "slave_monitor.html", gin.H{
		"pgid":  PageId,
		"slave": slave,
		"nav":   "slave",
	})
}

// PGExecutableDir 查看可执行文件的目录结构
func PGExecutableDir(c *gin.Context) {
	name := c.Query("name")
	executable, _ := new(dao.DaoExecutable).Get([]byte(name))
	c.HTML(http.StatusOK, "executable_dir.html", gin.H{
		"pgid":           PageId,
		"executableName": name,
		"nav":            "executable",
		"cmd":            executable.Cmd,
		"env":            strings.Join(executable.Env, ";"),
	})
}

// PGForward 网络转发管理
func PGForward(c *gin.Context) {
	c.HTML(http.StatusOK, "forward.html", gin.H{
		"pgid": PageId,
		"nav":  "forward",
	})
}

// PGNginx Nginx管理
func PGNginx(c *gin.Context) {
	slave := c.Param("slave")
	msg := ""
	onlineMap := make(map[string]struct{})
	online := protocol.AllUdpClient.GetAllKey()
	for _, v := range online {
		onlineMap[v] = struct{}{}
		if slave == "0" {
			slave = v
		}
	}
	_, ok := onlineMap[slave]
	if !ok && len(online) > 0 {
		msg = " 已经离线。"
		//slave = online[0]
	}

	c.HTML(http.StatusOK, "nginx.html", gin.H{
		"pgid":  PageId,
		"nav":   "nginx_manage",
		"msg":   msg,
		"Slave": slave,
	})
}

// PGEnvDeployed 环境部署
func PGEnvDeployed(c *gin.Context) {
	slave := c.Param("slave")
	msg := ""
	onlineMap := make(map[string]struct{})
	online := protocol.AllUdpClient.GetAllKey()
	for _, v := range online {
		onlineMap[v] = struct{}{}
		if slave == "0" {
			slave = v
		}
	}
	_, ok := onlineMap[slave]
	if !ok && len(online) > 0 {
		msg = " 已经离线。"
		//slave = online[0]
	}
	envCheckRes := &entity.EnvDeployedCheckRse{}
	envCheck := entity.EnvDeployedCheckArg{
		Software: []string{"docker", "nginx"},
	}
	// 没有在线 slave 时直接渲染空页面，避免等待 UDP 响应或空指针
	if len(online) == 0 || slave == "" || slave == "0" {
		msg = " 暂无在线服务器，请先部署并启动 slave。"
		c.HTML(http.StatusOK, "env_deployed.html", gin.H{
			"pgid":     PageId,
			"nav":      "env_deployed",
			"Slave":    slave,
			"Msg":      msg,
			"EnvCheck": envCheckRes,
		})
		return
	}

	// 获取 是否安装  docker  nginx
	buf, err := protocol.DataEncoder(envCheck)
	if err != nil {
		logger.Error("获取 是否安装 失败 err = ", err.Error())
		return
	}
	rse, err := UDPSend(slave, protocol.CMD_EnvDeployedCheck, buf)
	if err != nil {
		logger.Error(err)
		msg = " 下发任务失败：" + err.Error()
		c.HTML(http.StatusOK, "env_deployed.html", gin.H{
			"pgid":     PageId,
			"nav":      "env_deployed",
			"Slave":    slave,
			"Msg":      msg,
			"EnvCheck": envCheckRes,
		})
		return
	}
	tx, err := protocol.Get(rse)
	if err != nil || tx == nil {
		logger.Error("等待 slave 响应失败: ", err)
		msg = " 等待 slave 响应超时或失败。"
		c.HTML(http.StatusOK, "env_deployed.html", gin.H{
			"pgid":     PageId,
			"nav":      "env_deployed",
			"Slave":    slave,
			"Msg":      msg,
			"EnvCheck": envCheckRes,
		})
		return
	}
	defer protocol.Close(rse)
	data, err := WaitUDPResponse(tx, UDPResponseTimeout)
	if err != nil {
		logger.Error("查询 slave 环境失败: ", err)
		msg = " 查询失败：" + err.Error()
	} else if data != nil {
		if checkRse, ok := data.(*entity.EnvDeployedCheckRse); ok {
			logger.Info("rse = ", checkRse)
			envCheckRes = checkRse
		}
	}
	c.HTML(http.StatusOK, "env_deployed.html", gin.H{
		"pgid":     PageId,
		"nav":      "env_deployed",
		"Slave":    slave,
		"Msg":      msg,
		"EnvCheck": envCheckRes,
	})
}

// PGDir 目录&文件  功能: 文件上传 下载 删除 新建目录
func PGDir(c *gin.Context) {
	slave := c.Param("slave")
	msg := ""
	onlineMap := make(map[string]struct{})
	online := protocol.AllUdpClient.GetAllKey()
	for _, v := range online {
		onlineMap[v] = struct{}{}
		if slave == "0" {
			slave = v
		}
	}
	_, ok := onlineMap[slave]
	if !ok && len(online) > 0 {
		msg = " 已经离线。"
		//slave = online[0]
	}
	c.HTML(http.StatusOK, "slave_dir.html", gin.H{
		"pgid":  PageId,
		"slave": slave,
		"nav":   "slave",
		"Msg":   msg,
	})
}

func PGSSH(c *gin.Context) {
	ip := c.Query("ip")
	port := c.Query("port")
	user := c.Query("user")
	password := c.Query("password")
	c.HTML(http.StatusOK, "ssh.html", gin.H{
		"pgid":     PageId,
		"ip":       ip,
		"nav":      "slave",
		"port":     port,
		"user":     user,
		"password": password,
	})
}

// Settings Commander 设置页面（账号安全、IP 白名单、安全策略）
func Settings(c *gin.Context) {
	c.HTML(http.StatusOK, "settings.html", gin.H{
		"pgid": utils.IDMd5(),
		"nav":  "",
	})
}

// PGDocs 使用文档页面（未登录也可访问）
func PGDocs(c *gin.Context) {
	c.HTML(http.StatusOK, "docs.html", gin.H{
		"pgid": utils.IDMd5(),
		"nav":  "",
	})
}
