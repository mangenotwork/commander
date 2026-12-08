package handler

import (
	"sort"

	"github.com/mangenotwork/commander/common/entity"
	"github.com/mangenotwork/commander/common/utils"
	"github.com/mangenotwork/commander/master/dao"

	"github.com/gin-gonic/gin"
)

// MonitorRuleList  监控标准列表
func MonitorRuleList(c *gin.Context) {
	data, _ := new(dao.DaoMonitorRule).GetALL()
	APIOutPut(c, 0, 0, data, "")
}

// MonitorRuleCreate 新增监控标准
func MonitorRuleCreate(c *gin.Context) {
	slave := c.Request.PostFormValue("slave")
	maxCPU := c.Request.PostFormValue("max_cpu")
	maxMem := c.Request.PostFormValue("max_mem")
	maxDisk := c.Request.PostFormValue("max_disk")
	maxTx := c.Request.PostFormValue("max_tx")
	maxRx := c.Request.PostFormValue("max_rx")
	maxConnectNum := c.Request.PostFormValue("max_connect_num")
	err := new(dao.DaoMonitorRule).Set(slave, &entity.MonitorRule{
		Slave:         slave,
		MaxCPU:        utils.Num2Int(maxCPU),
		MaxMem:        utils.Num2Int(maxMem),
		MaxDisk:       utils.Num2Int(maxDisk),
		MaxTx:         utils.Num2Int(maxTx),
		MaxRx:         utils.Num2Int(maxRx),
		MaxConnectNum: utils.Num2Int(maxConnectNum),
	})
	if err != nil {
		APIOutPut(c, 1, 0, "", err.Error())
		return
	}
	APIOutPut(c, 0, 0, "", "成功")
}

func MonitorAlarmList(c *gin.Context) {
	pg := c.Query("pg")
	data := new(dao.DaoMonitorRule).GetAlarmALLPage(utils.Any2Int(pg))
	APIOutPut(c, 0, 0, data, "成功")
}

func MonitorAlarmDel(c *gin.Context) {
	id := c.Query("id")
	err := new(dao.DaoMonitorRule).DeleteAlarm(id)
	if err != nil {
		APIOutPut(c, 1, 0, "", err.Error())
		return
	}
	APIOutPut(c, 0, 0, "", "成功")
}

// OutMonitorData  输出监控采集的数据
type OutMonitorData struct {
	Date     string
	CPU      float32
	MEM      int
	Tx       float32
	Rx       float32
	MEMUsage int64
	MEMLimit int64
	Connect  int
}

func MonitorData(c *gin.Context) {
	slave := c.Query("slave")
	data := make([]*OutMonitorData, 0)
	// 获取最近一天的数据
	performance, _ := new(dao.DaoPerformance).GetPerformanceMinute(slave)
	for _, p := range performance {
		if p.CPU == nil {
			continue
		}
		d := &OutMonitorData{}
		d.Date = p.TimeStamp
		d.CPU = p.CPU.UseRate
		performanceMEM := int(float64(p.MEM.MemUsed) / float64(p.MEM.MemTotal) * 100)
		d.MEM = performanceMEM
		d.MEMUsage = p.MEM.MemUsed
		d.MEMLimit = p.MEM.MemTotal
		d.Tx = p.NetWork[0].Tx
		d.Rx = p.NetWork[0].Rx
		d.Connect = p.ConnectNum
		data = append(data, d)
	}
	sort.Slice(data, func(i, j int) bool {
		return data[i].Date < data[j].Date
	})
	APIOutPut(c, 0, 0, data, "成功")
}
