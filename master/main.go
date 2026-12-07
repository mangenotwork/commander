package main

import (
	"net/http"
	_ "net/http/pprof"
	"os"

	"github.com/mangenotwork/commander/common/check"
	"github.com/mangenotwork/commander/common/conf"
	"github.com/mangenotwork/commander/common/logger"
	"github.com/mangenotwork/commander/master/cron"
	"github.com/mangenotwork/commander/master/dao"
	"github.com/mangenotwork/commander/master/http_server"
	"github.com/mangenotwork/commander/master/udp_server"
)

func main() {
	conf.MasterInitConf()
	check.MasterInitPath()
	dao.DBInit()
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
