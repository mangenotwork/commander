package handler

import (
	"sort"
	"strings"

	"github.com/mangenotwork/commander/common/entity"
	"github.com/mangenotwork/commander/common/logger"
	"github.com/mangenotwork/commander/common/protocol"
	"github.com/mangenotwork/commander/common/utils"
	"github.com/mangenotwork/commander/master/dao"

	"github.com/gin-gonic/gin"
)

// SlaveDelete 删除离线 slave 服务器，并把服务器数据保存为快照
func SlaveDelete(c *gin.Context) {
	slave := strings.TrimSpace(c.Query("slave"))
	if slave == "" {
		APIOutPut(c, 1, 0, "", "服务器地址不能为空")
		return
	}
	if _, online := protocol.AllUdpClient.Get(slave); online {
		APIOutPut(c, 1, 0, "", "服务器当前在线，无法删除。请先停止 slave 并等待其离线后再操作")
		return
	}

	hostInfo, err := new(dao.DaoSlave).Get(slave)
	if err != nil {
		APIOutPut(c, 1, 0, "", "读取服务器数据失败: "+err.Error())
		return
	}
	if hostInfo == nil {
		APIOutPut(c, 1, 0, "", "未找到该服务器的数据")
		return
	}
	// 快照中记录为离线状态，避免历史快照显示成“在线”
	hostInfo.SlaveOnline = "离线"

	rule, _ := new(dao.DaoMonitorRule).Get(slave)
	perf, _ := new(dao.DaoPerformance).GetNowPerformance(slave)
	if perf != nil && perf.CPU == nil && (perf.MEM == nil || perf.MEM.MemTotal <= 0) {
		perf = nil
	}

	snapshot := &entity.SlaveSnapshot{
		ID:              utils.IDMd5(),
		Slave:           slave,
		DeleteTime:      utils.NowTimeStr(),
		Note:            "删除离线服务器时自动保存",
		HostInfo:        hostInfo,
		MonitorRule:     rule,
		LastPerformance: perf,
	}
	if err := new(dao.DaoSlaveSnapshot).Set(snapshot); err != nil {
		APIOutPut(c, 1, 0, "", "保存服务器快照失败: "+err.Error())
		return
	}

	// 快照保存成功后再删除线上数据；如果删除主机信息失败，同时回滚快照
	if err := new(dao.DaoSlave).Delete(slave); err != nil {
		_ = new(dao.DaoSlaveSnapshot).Delete(snapshot.ID)
		APIOutPut(c, 1, 0, "", "删除服务器失败: "+err.Error())
		return
	}
	if err := new(dao.DaoMonitorRule).Delete(slave); err != nil {
		logger.Error("删除服务器监控规则失败: ", err)
	}
	if err := new(dao.DaoPerformance).DeleteAll(slave); err != nil {
		logger.Error("删除服务器性能数据失败: ", err)
	}

	auditEvent(ClientIP(c), CurrentOperator(c), entity.AuditTypeOperate, "删除离线slave服务器",
		entity.AuditResultSuccess, slave+" 快照ID="+snapshot.ID)
	APIOutPut(c, 0, 1, snapshot, "服务器已删除，数据已保存到快照")
}

// SnapshotList 快照数据列表
func SnapshotList(c *gin.Context) {
	data, err := new(dao.DaoSlaveSnapshot).GetALL()
	if err != nil {
		APIOutPut(c, 1, 0, "", err.Error())
		return
	}
	sort.Slice(data, func(i, j int) bool {
		if data[i].DeleteTime == data[j].DeleteTime {
			return data[i].ID > data[j].ID
		}
		return data[i].DeleteTime > data[j].DeleteTime
	})
	APIOutPut(c, 0, len(data), data, "")
}

// SnapshotDelete 删除快照
func SnapshotDelete(c *gin.Context) {
	id := strings.TrimSpace(c.Query("id"))
	if id == "" {
		APIOutPut(c, 1, 0, "", "快照 ID 不能为空")
		return
	}
	if err := new(dao.DaoSlaveSnapshot).Delete(id); err != nil {
		APIOutPut(c, 1, 0, "", "删除快照失败: "+err.Error())
		return
	}
	auditEvent(ClientIP(c), CurrentOperator(c), entity.AuditTypeOperate, "删除slave快照",
		entity.AuditResultSuccess, id)
	APIOutPut(c, 0, 1, "", "快照已删除")
}

// PGSnapshot 快照数据页面
func PGSnapshot(c *gin.Context) {
	c.HTML(200, "snapshot.html", gin.H{
		"pgid": PageId,
		"nav":  "snapshot",
	})
}
