package http_server

import (
	"github.com/mangenotwork/commander/common/conf"
	"github.com/mangenotwork/commander/master/routers"

	"github.com/gin-gonic/gin"
)

func RunHttpServer() {
	go func() {
		gin.SetMode(gin.DebugMode)
		s := routers.Routers()
		s.Run(":" + conf.MasterConf.HttpServer.Prod)
	}()
}
