package handler

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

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

// parseMonitorRule 解析并校验监控规则参数
func parseMonitorRule(c *gin.Context) (*entity.MonitorRule, error) {
	slave := strings.TrimSpace(c.Request.PostFormValue("slave"))
	if slave == "" {
		return nil, fmt.Errorf("主机不能为空")
	}
	parse := func(name, label string) (int, error) {
		raw := strings.TrimSpace(c.Request.PostFormValue(name))
		if raw == "" {
			return 0, fmt.Errorf("%s不能为空", label)
		}
		v, err := strconv.Atoi(raw)
		if err != nil {
			return 0, fmt.Errorf("%s必须是整数", label)
		}
		if v < 1 {
			return 0, fmt.Errorf("%s必须大于 0", label)
		}
		return v, nil
	}
	maxCPU, err := parse("max_cpu", "CPU报警线")
	if err != nil {
		return nil, err
	}
	maxMem, err := parse("max_mem", "内存报警线")
	if err != nil {
		return nil, err
	}
	maxDisk, err := parse("max_disk", "磁盘报警线")
	if err != nil {
		return nil, err
	}
	maxTx, err := parse("max_tx", "网络TX报警线")
	if err != nil {
		return nil, err
	}
	maxRx, err := parse("max_rx", "网络RX报警线")
	if err != nil {
		return nil, err
	}
	maxConnectNum, err := parse("max_connect_num", "连接数报警线")
	if err != nil {
		return nil, err
	}
	for label, v := range map[string]int{"CPU报警线": maxCPU, "内存报警线": maxMem, "磁盘报警线": maxDisk} {
		if v > 100 {
			return nil, fmt.Errorf("%s不能超过 100", label)
		}
	}
	return &entity.MonitorRule{
		Slave:         slave,
		MaxCPU:        maxCPU,
		MaxMem:        maxMem,
		MaxDisk:       maxDisk,
		MaxTx:         maxTx,
		MaxRx:         maxRx,
		MaxConnectNum: maxConnectNum,
	}, nil
}

// saveMonitorRule 保存监控规则（新增与修改共用，key 为主机 IP）
func saveMonitorRule(c *gin.Context) {
	rule, err := parseMonitorRule(c)
	if err != nil {
		APIOutPut(c, 1, 0, "", err.Error())
		return
	}
	if err := new(dao.DaoMonitorRule).Set(rule.Slave, rule); err != nil {
		APIOutPut(c, 1, 0, "", err.Error())
		return
	}
	APIOutPut(c, 0, 1, rule, "保存成功")
}

// MonitorRuleCreate 新增监控标准
func MonitorRuleCreate(c *gin.Context) {
	saveMonitorRule(c)
}

// MonitorRuleModify 修改监控标准
func MonitorRuleModify(c *gin.Context) {
	saveMonitorRule(c)
}

// MonitorRuleDelete 删除指定主机的监控标准，恢复系统默认阈值
func MonitorRuleDelete(c *gin.Context) {
	slave := strings.TrimSpace(c.Query("slave"))
	if slave == "" {
		slave = strings.TrimSpace(c.Request.PostFormValue("slave"))
	}
	if slave == "" {
		APIOutPut(c, 1, 0, "", "主机不能为空")
		return
	}
	if err := new(dao.DaoMonitorRule).Delete(slave); err != nil {
		APIOutPut(c, 1, 0, "", err.Error())
		return
	}
	APIOutPut(c, 0, 1, "", "已恢复默认监控阈值")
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
