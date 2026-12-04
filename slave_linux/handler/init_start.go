package handler

import (
	"github.com/mangenotwork/commander/common/entity"
	"github.com/mangenotwork/commander/common/logger"
	"github.com/mangenotwork/commander/slave_linux/dao"
	"github.com/mangenotwork/commander/slave_linux/gateway"
)

func InitStart(){
	// 启动持久化的网关
	OpenGateway()

	gateway.TimingPersistenceIps()
}

func OpenGateway(){
	gatewayList, _ := new(dao.DaoGateway).GetALL()
	logger.Info("启动持久化的网关...... gatewayList = ", gatewayList)
	for _, v := range gatewayList {
		if v.IsClose == "0" {
			arg := &entity.GatewayArg{
				Ports : v.Ports,
				ProjectName : v.ProjectName,
				LVS : v.LVS,
				LVSModel : v.LVSModel,
			}
			gateway.RunGateway(arg)
		}
	}
}
