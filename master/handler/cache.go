package handler

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"os"
	"strings"

	"github.com/mangenotwork/commander/common/conf"
	"github.com/mangenotwork/commander/common/entity"
	"github.com/mangenotwork/commander/common/protocol"
	"github.com/mangenotwork/commander/common/utils"
	"github.com/mangenotwork/commander/master/dao"

	"github.com/gin-gonic/gin"
)

// CacheSize 持久化缓存文件大小
func CacheSize(c *gin.Context) {
	f, err := os.Open(conf.MasterConf.DBPath.Data)
	if err != nil {
		APIOutPut(c, 1, 0, err.Error(), "")
		return
	}
	fi, err := f.Stat()
	if err != nil {
		APIOutPut(c, 1, 0, err.Error(), "")
		return
	}
	APIOutPut(c, 1, 0, fi.Size(), "")
	return
}

// CacheList 持久化缓存列表
func CacheList(c *gin.Context) {
	list := dao.TableAll
	slaveList := protocol.AllUdpClient.GetAllKey()
	for _, v := range slaveList {
		tableName := fmt.Sprintf(dao.PerformanceBucketName, v)
		if dao.HasTable(tableName) {
			list = append(list, tableName)
		}
	}
	APIOutPut(c, 0, 1, list, "")
	return
}

// CacheDelete 删除持久化缓存
func CacheDelete(c *gin.Context) {
	name := c.Query("name")
	err := dao.ClearTable(name)
	if err != nil {
		APIOutPut(c, 0, 1, "", "刪除失敗:"+err.Error())
		return
	}
	err = dao.CreateTable(name)
	if err != nil {
		APIOutPut(c, 0, 1, "", "刪除失敗:"+err.Error())
		return
	}
	APIOutPut(c, 0, 1, "", "刪除成功!")
	return
}

// OperateList 操作与安全审计记录（支持按 type=security/operate 过滤）
func OperateList(c *gin.Context) {
	pg := utils.Num2Int(c.Query("pg"))
	typ := strings.TrimSpace(c.Query("type"))
	data, total := new(dao.DaoOperate).GetPage(pg, 10, typ)
	APIOutPut(c, 0, total, data, "")
	return
}

// OperateDelete 删除审计记录（优先按 key 删除，兼容旧前端只传 date）
func OperateDelete(c *gin.Context) {
	ip := ClientIP(c)
	key := strings.TrimSpace(c.Query("key"))
	date := strings.TrimSpace(c.Query("date"))
	if key != "" {
		if err := new(dao.DaoOperate).Del(key); err != nil {
			APIOutPut(c, 1, 0, "", err.Error())
			return
		}
		auditEvent(ip, CurrentOperator(c), entity.AuditTypeSecurity, entity.AuditAuditDelete, entity.AuditResultSuccess, key)
		APIOutPut(c, 0, 1, "", "ok")
		return
	}
	if date == "" {
		APIOutPut(c, 1, 0, "", "参数 key/date 不能为空")
		return
	}
	n, err := new(dao.DaoOperate).DeleteByDate(date)
	if err != nil {
		APIOutPut(c, 1, 0, "", err.Error())
		return
	}
	auditEvent(ip, CurrentOperator(c), entity.AuditTypeSecurity, entity.AuditAuditDelete, entity.AuditResultSuccess,
		fmt.Sprintf("%s（%d 条）", date, n))
	APIOutPut(c, 0, n, "", "ok")
	return
}

// OperateExport 导出审计记录为 CSV（支持 type / begin / end 过滤）
func OperateExport(c *gin.Context) {
	typ := strings.TrimSpace(c.Query("type"))
	begin := strings.TrimSpace(c.Query("begin"))
	end := strings.TrimSpace(c.Query("end"))
	data := new(dao.DaoOperate).Export(typ, begin, end)
	auditEvent(ClientIP(c), CurrentOperator(c), entity.AuditTypeSecurity, entity.AuditAuditExport,
		entity.AuditResultSuccess, fmt.Sprintf("%d 条", len(data)))

	buf := &bytes.Buffer{}
	w := csv.NewWriter(buf)
	_ = w.Write([]string{"事件时间", "类型", "账号", "客户端IP", "结果", "描述", "补充信息"})
	for _, v := range data {
		account := v.Account
		if strings.TrimSpace(account) == "" {
			account = "未记录"
		}
		_ = w.Write([]string{v.Date, v.Type, account, v.ClientIp, v.Result, v.Note, v.Detail})
	}
	w.Flush()

	c.Header("Content-Type", "text/csv; charset=utf-8")
	c.Header("Content-Disposition", "attachment; filename=commander-audit-"+utils.NowTimeStrT2()+".csv")
	_, _ = c.Writer.Write([]byte("\xEF\xBB\xBF")) // UTF-8 BOM，便于 Excel 正常显示中文
	_, _ = c.Writer.Write(buf.Bytes())
}
