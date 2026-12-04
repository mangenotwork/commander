package main

import (
	"github.com/mangenotwork/commander/common/check"
	"github.com/mangenotwork/commander/common/conf"
	"github.com/mangenotwork/commander/common/protocol"
	"github.com/mangenotwork/commander/slave_linux/dao"
	"github.com/mangenotwork/commander/slave_linux/fileser"
	"github.com/mangenotwork/commander/slave_linux/handler"
	"log"
	"net/http"
	_ "net/http/pprof"
)

func main(){
	conf.SlaveInitConf()

	check.SlaveInitPath()

	dao.DBInit()
	log.Println("启动服务......")

	// 初始化启动
	handler.InitStart()

	go protocol.UDPClient(handler.InitHandler(), handler.InitFunc, handler.ErrFunc)

	// http/pprof
	go func() {
		http.ListenAndServe("127.0.0.1:7070", nil)
	}()

	// file server
	go func() {
		fileser.Run()
	}()

	select {

	}
}