package main

import (
	"net/http"
	_ "net/http/pprof"

	"github.com/mangenotwork/commander/common/check"
	"github.com/mangenotwork/commander/common/conf"
	"github.com/mangenotwork/commander/common/logger"
	"github.com/mangenotwork/commander/master/cron"
	"github.com/mangenotwork/commander/master/dao"
	"github.com/mangenotwork/commander/master/http_server"
	"github.com/mangenotwork/commander/master/udp_server"
)

func main(){
	conf.MasterInitConf()
	check.MasterInitPath()
	dao.DBInit()
	logger.Info("启动服务......")

	// 启动 Master UDP 服务
	udp_server.RunUDPServer()

	// 启动 Web客户端
	http_server.RunHttpServer()

	// 启动 http/pprof
	go func() {
		_=http.ListenAndServe("127.0.0.1:6060", nil)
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