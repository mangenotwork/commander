package handler

import (
	"github.com/gin-gonic/gin"
	"github.com/mangenotwork/commander/common/entity"
	"github.com/mangenotwork/commander/common/protocol"
)

// DeployedCheck 检测目标服务器上软件是否已安装
func DeployedCheck(c *gin.Context) {
	slave := c.Query("slave")
	arg := entity.EnvDeployedCheckArg{
		Software: []string{"docker", "nginx"},
	}
	buf, err := protocol.DataEncoder(arg)
	if err != nil {
		APIOutPut(c, 1, 0, "", err.Error())
		return
	}
	UDPSendOutHttp(c, slave, protocol.CMD_EnvDeployedCheck, buf)
}

// DeployedInstallDocker 安装docker
func DeployedInstallDocker(c *gin.Context) {
	slave := c.Query("slave") // ip
	if _, err := UDPSend(slave, protocol.CMD_InstallDocker, []byte("")); err != nil {
		APIOutPut(c, 1, 0, "", err.Error())
		return
	}
	APIOutPut(c, 0, 1, "", "安装指令已下发，安装可能需要一段时间，请稍后重新检测")
}

// DeployedRemoveDocker 卸载docker
func DeployedRemoveDocker(c *gin.Context) {
	slave := c.Query("slave") // ip
	if _, err := UDPSend(slave, protocol.CMD_RemoveDocker, []byte("")); err != nil {
		APIOutPut(c, 1, 0, "", err.Error())
		return
	}
	APIOutPut(c, 0, 1, "", "卸载指令已下发，请稍后重新检测")
}

// DeployedInstallNginx 安装nginx
func DeployedInstallNginx(c *gin.Context) {
	slave := c.Query("slave") // ip
	if _, err := UDPSend(slave, protocol.CMD_InstallNginx, []byte("")); err != nil {
		APIOutPut(c, 1, 0, "", err.Error())
		return
	}
	APIOutPut(c, 0, 1, "", "安装指令已下发，安装可能需要一段时间，请稍后重新检测")
}

// DeployedRemoveNginx 卸载nginx
func DeployedRemoveNginx(c *gin.Context) {
	slave := c.Query("slave") // ip
	if _, err := UDPSend(slave, protocol.CMD_RemoveNginx, []byte("")); err != nil {
		APIOutPut(c, 1, 0, "", err.Error())
		return
	}
	APIOutPut(c, 0, 1, "", "卸载指令已下发，请稍后重新检测")
}
