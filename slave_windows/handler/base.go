package handler

import (
	"fmt"
	"log"
	"net"
	"time"

	"github.com/mangenotwork/commander/common/entity"
	"github.com/mangenotwork/commander/common/protocol"
	"github.com/mangenotwork/commander/common/utils"
	"github.com/mangenotwork/commander/slave_windows/win"
)

var InitFunc = []func(conn *net.UDPConn){Health, ReportHostInfo}

var ErrFunc = []func(){}

func InitHandler() protocol.Handler {
	return protocol.Handler{
		protocol.CMD_Health:           Hello,
		protocol.CMD_ReportHostInfo:   CMDReportHostInfo,
		protocol.CMD_HaveDocker:       HaveDocker,
		protocol.CMD_DockerInfo:       DockerInfo,
		protocol.CMD_DockerPS:         DockerPs,
		protocol.CMD_DockerImages:     DockerImages,
		protocol.CMD_DockerPull:       DockerPull,
		protocol.CMD_DockerRun:        DockerRun,
		protocol.CMD_DockerStop:       DockerStop,
		protocol.CMD_DockerRm:         DockerRm,
		protocol.CMD_DockerRmi:        DockerRmi,
		protocol.CMD_ContainerLog:     ContainerLog,
		protocol.CMD_ContainerTop:     ContainerTop,
		protocol.CMD_ContainerRename:  ContainerRename,
		protocol.CMD_ContainerRestart: ContainerRestart,
		protocol.CMD_ContainerPause:   ContainerPause,
		protocol.CMD_DockerStateS:     DockerStateS,
		protocol.CMD_SlaveProcessList: SlaveProcessList,
		protocol.CMD_SlaveENVList:     SlaveENVList,
		protocol.CMD_SlaveDiskInfo:    SlaveDiskInfo,
		//protocol.CMD_SlavePathInfo:    SlavePathInfo,
		//protocol.CMD_ExecutableDeploy: ExecutableDeploy,
		//protocol.CMD_SlavePortInfo:    SlavePortInfo,
		//protocol.CMD_ProcessKill:      ProcessKill,
		//protocol.CMD_ExecutableRunState: ExecutableRunState,
		//protocol.CMD_ExecutablePIDLog: ExecutablePIDLog,
		//protocol.CMD_ExecutableKill:   ExecutableKill,
		//protocol.CMD_SlaveProcessInfo: SlaveProcessInfo,
	}
}

// Health 心跳：每 5 秒上报一次性能数据。
// 注意：master 用 gzip(json) 解码心跳数据（protocol.DataEncoder），
// 因此这里必须发送标准的 SlavePerformance，而不是普通字符串，
// 否则 master 端会持续打印 "unexpected EOF"。
func Health(conn *net.UDPConn) {
	for {
		performance := gatherPerformance()
		buf, err := protocol.DataEncoder(performance)
		if err != nil {
			log.Println("编码性能数据失败: ", err)
			time.Sleep(5 * time.Second)
			continue
		}
		packate, err := protocol.Packet(protocol.CMD_Health, "", buf)
		if err != nil {
			log.Println("打包心跳失败: ", err)
			time.Sleep(5 * time.Second)
			continue
		}
		if _, err := conn.Write(packate); err != nil {
			log.Println("发送心跳失败: ", err)
		}
		time.Sleep(5 * time.Second)
	}
}

// gatherPerformance 采集 Windows 主机性能数据
func gatherPerformance() *entity.SlavePerformance {
	performance := &entity.SlavePerformance{
		TimeStamp: utils.NowTimeStr(),
	}
	// CPU 使用率
	performance.CPU = &entity.CPUUseRate{
		CPU:     "Windows",
		UseRate: float32(win.GetCPUUse()),
	}
	// 内存
	performance.MEM = win.WindowsGetProcMemInfo()
	// 磁盘
	performance.Disk = win.WindowsGetDiskInfo()
	// 网络 IO
	performance.NetWork = win.GetNetIOFromCMD()
	// TCP 连接数
	performance.ConnectNum = win.GetTcpConnCount()
	return performance
}

// ReportHostInfo 周期性上报主机信息：
// master 重启或早期丢包后，slave 也能在下一个周期重新注册，而不需要重启 slave。
func ReportHostInfo(conn *net.UDPConn) {
	for {
		reportHostInfoOnce(conn)
		time.Sleep(30 * time.Second)
	}
}

// reportHostInfoOnce 上报一次主机信息
func reportHostInfoOnce(conn *net.UDPConn) {
	info := hostInfo()
	buf, err := protocol.GobEncoder(info)
	if err != nil {
		fmt.Println(err)
		return
	}
	packate, err := protocol.Packet(protocol.CMD_ReportHostInfo, "", buf)
	if err != nil {
		log.Println(err)
		return
	}
	_, _ = conn.Write(packate)
}

func Hello(ctx *protocol.HandlerCtx) {
	data := ctx.Stream.Data
	log.Println("Hello,Hello，Hello，")
	log.Println(string(data))

	// 应答
	err := ctx.Send([]byte("收到"))
	if err != nil {
		log.Println(err)
		return
	}
}
