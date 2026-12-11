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

func main() {
	conf.SlaveInitConf()

	check.SlaveInitPath()

	dao.DBInit()

	// 初始化 UDP 通讯加密。必须在 UDP 客户端启动前完成。
	if err := initCrypto(); err != nil {
		log.Println("UDP 加密初始化失败，服务终止: ", err)
		return
	}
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

	select {}
}

// initCrypto 从 configs.yaml 的 crypto 段初始化 UDP 加密层。
func initCrypto() error {
	c := conf.SlaveConf.Crypto
	if c == nil {
		return nil // 未配置则保持 v1 明文，向后兼容
	}
	return protocol.InitCrypto(protocol.CryptoConfig{
		Enable:     c.Enable,
		Mode:       protocol.CryptoMode(c.Mode),
		Secret:     c.Secret,
		SlaveID:    c.SlaveID,
		TimeWindow: c.TimeWindow,
	})
}
