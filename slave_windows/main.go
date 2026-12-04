package main

import (
	"github.com/mangenotwork/commander/common/conf"
	"github.com/mangenotwork/commander/common/protocol"
	"github.com/mangenotwork/commander/slave_windows/handler"
	"log"
)

func main(){
	conf.SlaveInitConf()
	log.Println("启动服务......")
	protocol.UDPClient(handler.InitHandler(), handler.InitFunc, handler.ErrFunc)
	for{}
}