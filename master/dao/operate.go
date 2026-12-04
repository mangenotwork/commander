package dao

import (
	"encoding/json"
	"sort"
	"strings"

	"github.com/mangenotwork/commander/common/entity"
	"github.com/mangenotwork/commander/common/logger"
	"github.com/mangenotwork/commander/common/utils"
	"github.com/boltdb/bolt"
)

// TABLE_Operate 表名 operate：操作/安全审计记录，key 为“时间 + 随机串”
const TABLE_Operate = "operate"

var OperateUrlMap map[string]string = map[string]string{
	"/login":                               "登录操作",
	"/register":                            "注册操作",
	"/api/slave/process/kill":              "结束一个进程",
	"/api/docker/stop":                     "docker stop 操作",
	"/api/docker/rm":                       "docker rm 操作",
	"/api/docker/rmi":                      "docker rmi 操作",
	"/api/docker/pull":                     "docker pull 操作",
	"/api/docker/run":                      "dcoker run	操作",
	"/api/docker/top":                      "查看容器进程  docker top 操作",
	"/api/docker/rename":                   "修改容器名称 docker rename 操作",
	"/api/docker/restart":                  "容器重启  docker restart	操作",
	"/api/docker/pause":                    "容器暂停  docker pause	操作",
	"/api/docker/state":                    "实时监控容器性能 操作",
	"/api/executable/upload":               "上传可执行文件 操作",
	"/api/executable/download":             "下载可执行文件 操作",
	"/api/executable/delete":               "删除可执行文件 操作",
	"/api/executable/deploy":               "部署可执行文件操作",
	"/api/executable/task/delete":          "刪除已經執行的可执行文件任務  如果正在執行無法刪除 操作",
	"/api/executable/task/run":             "启动可执行文件任务操作",
	"/api/executable/task/kill":            "停止已經執行的可執行文件	操作",
	"/api/executable/task/restart":         "重啓已經執行的可执行文件進程 操作",
	"/api/monitor/rule/create":             "新增监控标准 操作",
	"/api/monitor/alarm/del":               "报警删除 操作",
	"/api/project/executable/create":       "新建 executable项目操作",
	"/api/project/executable/run":          " 部署executable项目操作",
	"/api/project/executable/download":     "下载executable项目操作",
	"/api/project/docker/create":           "新建docker容器项目	操作",
	"/api/project/docker/update":           "更新并重启容器项目操作",
	"/api/project/docker/update/image":     "更新项目的镜像，并重启操作",
	"/api/project/docker/update/duplicate": "更新副本数量操作",
	"/api/project/docker/run":              "部署docker项目操作",
	"/api/project/docker/container":        "查看项目下的docker容器 操作",
	"/api/project/docker/list":             "docker容器项目列表操作",
	"/api/gateway/run":                     "启动一个网关操作",
	"/api/gateway/list":                    "网关列表操作",
	"/api/gateway/delete":                  "删除一个网关操作",
	"/api/gateway/update/port":             "修改网关端口映射操作",
	"/api/cache/delete":                    "删除缓存操作",
	"/api/slave/hosts/update":              "修改 hosts 文件",
}

type DaoOperate struct{}

// Set 兼容旧调用：按请求 URL 记录业务操作（只记录 OperateUrlMap 中登记过的接口）
func (dao *DaoOperate) Set(clientIp, url string) error {
	note, ok := OperateUrlMap[url]
	if !ok {
		return nil
	}
	return dao.SetEvent(clientIp, "", entity.AuditTypeOperate, note, entity.AuditResultSuccess, "")
}

// SetEvent 写入一条审计记录
func (dao *DaoOperate) SetEvent(clientIp, account, typ, note, result, detail string) error {
	if typ == "" {
		typ = entity.AuditTypeOperate
	}
	if result == "" {
		result = entity.AuditResultSuccess
	}
	date := utils.NowTimeStr()
	key := date + "-" + utils.IDMd5()[:10]
	data := &entity.Operate{
		Key:      key,
		Date:     date,
		ClientIp: clientIp,
		Note:     note,
		Type:     typ,
		Account:  account,
		Result:   result,
		Detail:   detail,
	}
	return Set(TABLE_Operate, key, data)
}

// list 读取审计记录（typ 为空表示全部），按时间倒序
func (dao *DaoOperate) list(typ string) ([]*entity.Operate, error) {
	data := make([]*entity.Operate, 0)
	db := OpenDB()
	err := db.View(func(tx *bolt.Tx) error {
		b := tx.Bucket([]byte(TABLE_Operate))
		if b == nil {
			return nil
		}
		c := b.Cursor()
		for k, v := c.First(); k != nil; k, v = c.Next() {
			item := &entity.Operate{}
			if err := json.Unmarshal(v, item); err != nil {
				logger.Error(err)
				continue
			}
			item.Key = string(k)
			if typ != "" && item.Type != typ {
				continue
			}
			data = append(data, item)
		}
		return nil
	})
	sort.Slice(data, func(i, j int) bool {
		if data[i].Date == data[j].Date {
			return data[i].Key > data[j].Key
		}
		return data[i].Date > data[j].Date
	})
	return data, err
}

// GetALL 读取最近 100 条审计记录（兼容旧代码）
func (dao *DaoOperate) GetALL() ([]*entity.Operate, []string) {
	data, _ := dao.list("")
	keys := make([]string, 0, len(data))
	limited := data
	if len(limited) > 100 {
		limited = limited[:100]
	}
	for _, v := range limited {
		keys = append(keys, v.Key)
	}
	return limited, keys
}

// GetPage 分页读取审计记录，返回当前页数据与总数
func (dao *DaoOperate) GetPage(pg, size int, typ string) ([]*entity.Operate, int) {
	if size <= 0 {
		size = 10
	}
	if pg < 0 {
		pg = 0
	}
	all, _ := dao.list(typ)
	total := len(all)
	start := pg * size
	if start > total {
		start = total
	}
	end := start + size
	if end > total {
		end = total
	}
	page := make([]*entity.Operate, 0, end-start)
	page = append(page, all[start:end]...)
	return page, total
}

// GetALLPage 兼容旧分页接口
func (dao *DaoOperate) GetALLPage(pg int) []*entity.Operate {
	data, _ := dao.GetPage(pg, 10, "")
	return data
}

// Del 按 key 删除一条记录
func (dao *DaoOperate) Del(key string) error {
	return Delete(TABLE_Operate, key)
}

// DeleteByDate 按日期删除（兼容旧前端只传 date 的情况），返回删除条数
func (dao *DaoOperate) DeleteByDate(date string) (int, error) {
	data, _ := dao.list("")
	n := 0
	for _, v := range data {
		if v.Date == date || strings.HasPrefix(v.Key, date) {
			if err := dao.Del(v.Key); err != nil {
				return n, err
			}
			n++
		}
	}
	return n, nil
}

// Cleanup 清理超过保留天数的审计记录，返回清理条数
func (dao *DaoOperate) Cleanup(auditRetentionDays int) int {
	if auditRetentionDays <= 0 {
		return 0
	}
	cutoff := utils.Unix2Date(utils.DayAgo(auditRetentionDays))
	data, _ := dao.list("")
	n := 0
	for _, v := range data {
		if v.Date < cutoff {
			if err := dao.Del(v.Key); err == nil {
				n++
			}
		}
	}
	return n
}

// Export 导出审计记录（typ 为空表示全部；begin/end 为空表示不限制日期）
func (dao *DaoOperate) Export(typ, beginDate, endDate string) []*entity.Operate {
	data, _ := dao.list(typ)
	rse := make([]*entity.Operate, 0, len(data))
	for _, v := range data {
		if beginDate != "" && v.Date < beginDate {
			continue
		}
		if endDate != "" && v.Date > endDate {
			continue
		}
		rse = append(rse, v)
	}
	return rse
}