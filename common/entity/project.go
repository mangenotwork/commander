package entity

// ProjectDocker docker容器项目
type ProjectDocker struct {
	Name         string `json:"docker_name"`       // 项目名称
	Note         string `json:"docker_note"`       // 项目备注
	IsGateway    string `json:"docker_is_gateway"` // 是否启动网关 0不启动， 1启动
	Port         string `json:"docker_port"`       // 占用端口
	Image        string `json:"docker_image"`      // 镜像
	User         string `json:"docker_user"`       // 账号
	Password     string `json:"docker_password"`   // 密码
	Env          string `json:"docker_env"`        // 环境变量
	Volume       string `json:"docker_volume"`     // Volume
	Duplicate    string `json:"docker_duplicate"`  // 副本数量
	CreateTime   string `json:"create_time"`
	GatewaySlave string `json:"gateway_slave"`
	GatewayPort  string `json:"gateway_port"`
	UpdateTime   string `json:"update_time"`
}

// RegisterIpToGatewayArg 注册地址到网关
type RegisterIpToGatewayArg struct {
	Key string
	Ip  string
}

// RegisterIpUpdateArg 通知网关更新
type RegisterIpUpdateArg struct {
	Project    string
	TargetPort string
}
