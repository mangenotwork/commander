package entity

// Task 任务
type Task struct {
	ID       string
	IP       string
	Result   interface{} // 任务日志等等
	State    int         // 1: 进行中， 2: 完成, 3: 中断
	StateStr string
	Create   string // 任务创建时间
	Note     string // 任务描述
}

// Operate  操作/安全审计记录
type Operate struct {
	Key      string `json:"Key,omitempty"` // 存储 key（删除时使用）
	Date     string // 事件时间
	ClientIp string // 客户端 IP
	Note     string // 事件描述
	Type     string // 事件类型：security / operate
	Account  string // 账号
	Result   string // 结果：success / fail
	Detail   string // 补充信息
}
