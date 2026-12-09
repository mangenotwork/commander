package entity

// SlaveSnapshot 被删除 slave 服务器的数据快照
type SlaveSnapshot struct {
	ID              string            `json:"id"`
	Slave           string            `json:"slave"`
	DeleteTime      string            `json:"delete_time"`
	Note            string            `json:"note"`
	HostInfo        *HostInfo         `json:"host_info"`
	MonitorRule     *MonitorRule      `json:"monitor_rule,omitempty"`
	LastPerformance *SlavePerformance `json:"last_performance,omitempty"`
}
