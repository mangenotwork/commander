package main

import (
	"net/http"
	_ "net/http/pprof"
	"os"

	"github.com/mangenotwork/commander/common/check"
	"github.com/mangenotwork/commander/common/conf"
	"github.com/mangenotwork/commander/common/logger"
	"github.com/mangenotwork/commander/common/protocol"
	"github.com/mangenotwork/commander/master/cron"
	"github.com/mangenotwork/commander/master/dao"
	"github.com/mangenotwork/commander/master/http_server"
	"github.com/mangenotwork/commander/master/raftcluster"
	"github.com/mangenotwork/commander/master/udp_server"
)

func main() {
	conf.MasterInitConf()
	check.MasterInitPath()
	dao.DBInit()

	// 初始化 UDP 通讯加密。必须在 UDP 服务启动前完成。
	if err := initCrypto(); err != nil {
		logger.Error("UDP 加密初始化失败，服务终止: ", err)
		panic(err)
	}

	// 初始化 Raft 集群。必须在 DBInit 之后、UDP/HTTP 服务启动之前。
	// 成功后把 raft 实例注入 dao，使所有写操作经 Raft 复制。
	if err := initRaft(); err != nil {
		logger.Error("Raft 集群初始化失败，服务终止: ", err)
		panic(err)
	}
	logger.Info("启动服务......")

	// 启动 Master UDP 服务
	udp_server.RunUDPServer()

	// 启动 Web客户端
	http_server.RunHttpServer()

	// 启动 http/pprof
	// 默认监听 127.0.0.1:6060；如有冲突（例如本机同时运行多个 master）
	// 可通过环境变量 COMMANDER_PPROF_ADDR 指定其它地址。
	go func() {
		addr := os.Getenv("COMMANDER_PPROF_ADDR")
		if addr == "" {
			addr = "127.0.0.1:6060"
		}
		_ = http.ListenAndServe(addr, nil)
	}()

	// 启动定时任务
	go func() {
		cron.ClearPerformance()
	}()
	// 审计日志保留与登录锁定清理
	go func() {
		cron.ClearOperate()
	}()

	select {}

}

// initRaft 从 configs.yaml 的 raft 段初始化集群，并把提交器注入 dao。
func initRaft() error {
	c := conf.MasterConf.Raft
	if c == nil || !c.Enable {
		return nil // 未启用则保持单机模式
	}
	cluster, err := raftcluster.Init(raftcluster.Config{
		Enabled:           c.Enable,
		NodeID:            c.NodeID,
		BindAddr:          c.BindAddr,
		Advertise:         c.Advertise,
		Peers:             c.Peers,
		RaftDir:           c.RaftDir,
		LeaderHTTP:        c.LeaderHTTP,
		Bootstrap:         c.Bootstrap,
		SnapshotThreshold: c.SnapshotThreshold,
	})
	if err != nil {
		return err
	}
	// 注入 dao 作为写提交器；Follower 的写会被拒绝并由 Web 层重定向到 Leader。
	dao.SetSubmitter(cluster)
	return nil
}

// initCrypto 从 configs.yaml 的 crypto 段初始化 UDP 加密层。
func initCrypto() error {
	c := conf.MasterConf.Crypto
	if c == nil {
		return nil // 未配置则保持 v1 明文，向后兼容
	}
	return protocol.InitCrypto(protocol.CryptoConfig{
		Enable:     c.Enable,
		Mode:       protocol.CryptoMode(c.Mode),
		Secret:     c.Secret,
		TimeWindow: c.TimeWindow,
	})
}
