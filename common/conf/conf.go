package conf

import (
	"encoding/json"
	"io/ioutil"
	"os"

	"github.com/mangenotwork/commander/common/entity"
	"github.com/mangenotwork/commander/common/logger"

	yaml "gopkg.in/yaml.v3"
)

var MasterConf *masterConfigs
var SlaveConf *slaveConfigs

// masterConfigs master 配置
type masterConfigs struct {
	HttpServer *HttpServer     `yaml:"httpServer"`
	UdpServer  *UdpServer      `yaml:"udpServer"`
	TcpServer  *TcpServer      `yaml:"tcpServer"`
	Jwt        *Jwt            `yaml:"jwt"`
	DBPath     *DBPath         `yaml:"dbPath"`
	Security   *SecurityConfig `yaml:"security"`
	Crypto     *CryptoConfig   `yaml:"crypto"`
	Raft       *RaftConfig     `yaml:"raft"`
}

// slaveConfigs slave 配置
type slaveConfigs struct {
	Master     *MasterInfo      `yaml:"master"`
	MasterHttp string           `yaml:"masterHttp"`
	DBPath     *DBPath          `yaml:"dbPath"`
	FileServer *SlaveFileServer `yaml:"fileServer"`
	Crypto     *CryptoConfig    `yaml:"crypto"`
}

// CryptoConfig UDP 通讯加密配置（master 与 slave 共用）
// Secret 支持 ${ENV_NAME} 从环境变量读取，避免密钥硬编码进配置文件。
type CryptoConfig struct {
	Enable     bool   `yaml:"enable"`
	Mode       string `yaml:"mode"`       // off / relaxed / strict，默认 strict
	Secret     string `yaml:"secret"`     // 32 字节的 hex 或 base64
	SlaveID    string `yaml:"slaveId"`    // 仅 slave 需要，作为 KeyID 参与认证
	TimeWindow int    `yaml:"timeWindow"` // 防重放时间窗（秒），默认 60
}

// RaftConfig master 集群（Raft）配置，仅 master 使用。
type RaftConfig struct {
	Enable            bool     `yaml:"enable"`            // 是否启用集群模式
	NodeID            string   `yaml:"nodeId"`            // 本节点唯一 ID
	BindAddr          string   `yaml:"bindAddr"`          // raft 传输监听 host:port
	Advertise         string   `yaml:"advertise"`         // 对外通告地址 host:port（默认同 bindAddr）
	Peers             []string `yaml:"peers"`             // 初始成员，格式 "id/raftAddr@httpAddr"
	RaftDir           string   `yaml:"raftDir"`           // raft 数据与快照目录
	LeaderHTTP        string   `yaml:"leaderHttp"`        // 本节点 HTTP 地址 host:port，供重定向
	Bootstrap         bool     `yaml:"bootstrap"`         // 是否首次引导集群
	SnapshotThreshold uint64   `yaml:"snapshotThreshold"` // 快照阈值（日志条数）
}

// HttpServer http服务
type HttpServer struct {
	Prod string `yaml:"prod"`
}

// UdpServer udp服务
type UdpServer struct {
	Prod int `yaml:"prod"`
}

// TcpServer tcp服务
type TcpServer struct {
	Prod int `yaml:"prod"`
}

// UdpClient udp客户端
type UdpClient struct {
	Prod string `yaml:"prod"`
}

// MasterInfo master信息
type MasterInfo struct {
	Host string `yaml:"host"`
	Port int    `yaml:"port"`
}

// Jwt jwt配置
type Jwt struct {
	Secret string `yaml:"secret"`
	Expire int    `yaml:"expire"`
}

// DBPath 数据持久化db文件保存路径
type DBPath struct {
	Data        string `yaml:"data"`
	Performance string `yaml:"performance"`
}

// SlaveFileServer Slave 文件服务
type SlaveFileServer struct {
	Port   string `yaml:"port"`
	Secret string `yaml:"secret"`
}

// SecurityConfig master 安全策略配置（configs.yaml 中 security 段）
type SecurityConfig struct {
	PasswordExpireDays int      `yaml:"passwordExpireDays"` // 密码有效期（天），默认 30
	LoginFailLimit     int      `yaml:"loginFailLimit"`     // 登录失败阈值，默认 5
	LockMinutes        int      `yaml:"lockMinutes"`        // 锁定时长（分钟），默认 30
	AuditRetentionDays int      `yaml:"auditRetentionDays"` // 审计保留天数，默认 90
	TrustedProxies     []string `yaml:"trustedProxies"`     // 可信代理 IP/CIDR
}

// InitConf 读取yaml文件
// 获取配置
func InitConf(obj interface{}) {
	appConfigPath := "configs.yaml"
	if !fileExists(appConfigPath) {
		panic("【启动失败】 未找到配置文件!")
	}
	logger.Info("[启动]读取配置文件:", appConfigPath)
	//读取yaml文件到缓存中
	config, err := ioutil.ReadFile(appConfigPath)
	if err != nil {
		panic("【启动失败】读取配置文件" + err.Error())
	}
	err = yaml.Unmarshal(config, obj)
	if err != nil {
		panic("【启动失败】读取配置文件" + err.Error())
	}
	b, _ := json.Marshal(obj)
	logger.Info("[conf arg] ", string(b))
}

// MasterInitConf 初始化master配置
func MasterInitConf() {
	InitConf(&MasterConf)
}

// SlaveInitConf 初始化slave配置
func SlaveInitConf() {
	InitConf(&SlaveConf)
}

func fileExists(name string) bool {
	if _, err := os.Stat(name); err != nil {
		if os.IsNotExist(err) {
			return false
		}
	}
	return true
}

// MasterSecurity 返回当前生效的安全策略（configs.yaml 未配置时使用默认值）
func MasterSecurity() *entity.SecuritySettings {
	settings := &entity.SecuritySettings{
		PasswordExpireDays: 30,
		LoginFailLimit:     5,
		LockMinutes:        30,
		AuditRetentionDays: 90,
	}
	if MasterConf == nil || MasterConf.Security == nil {
		return settings
	}
	s := MasterConf.Security
	if s.PasswordExpireDays > 0 {
		settings.PasswordExpireDays = s.PasswordExpireDays
	}
	if s.LoginFailLimit > 0 {
		settings.LoginFailLimit = s.LoginFailLimit
	}
	if s.LockMinutes > 0 {
		settings.LockMinutes = s.LockMinutes
	}
	if s.AuditRetentionDays > 0 {
		settings.AuditRetentionDays = s.AuditRetentionDays
	}
	settings.TrustedProxies = s.TrustedProxies
	return settings
}
