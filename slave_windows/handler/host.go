package handler

import (
	"fmt"
	"log"
	"os"

	"github.com/mangenotwork/commander/common/entity"
	"github.com/mangenotwork/commander/common/enum"
	"github.com/mangenotwork/commander/common/protocol"
	"github.com/mangenotwork/commander/common/utils"
	"github.com/mangenotwork/commander/slave_windows/win"
)

// hostInfo 获取主机信息
func hostInfo() *entity.HostInfo {
	info := &entity.HostInfo{
		SlaveVersion: enum.SlaveVersion,
	}
	//主机名称
	info.HostName = win.GetComputerName()
	log.Println("主机名称 = ", info.HostName)
	//系统平台
	info.SysType = win.WindowsGetOsInfo()
	log.Println("系统平台 = ", info.SysType)
	//系统版本 os_name+版号
	info.OsName = win.WindowsGetOsInfo()
	log.Println("系统版本 os_name+版号 = ", info.OsName)
	//TODO 系统架构
	info.SysArchitecture = utils.GetSysArch()
	log.Println("系统架构 = ", info.SysArchitecture)
	//CPU核心数
	info.CpuCoreNumber = utils.GetCpuCoreNumber()
	log.Println("CPU核心数 = ", info.CpuCoreNumber)
	//CPU name
	info.CpuName = win.GetCpuName()
	//info.CpuName = ""
	log.Println("CPU name = ", info.CpuName)
	//CPU ID
	info.CpuID = win.GetCpuId()
	log.Println("CPU ID = ", info.CpuID)
	//主板ID
	info.BaseBoardID = win.GetBaseBoardID()
	log.Println("主板ID = ", info.BaseBoardID)
	//内存总大小 MB
	info.MemTotal = win.WindowsGetMemoryTotal()
	log.Println("内存总大小 MB = ", info.MemTotal)
	//磁盘信息, //磁盘总大小 MB
	diskTotal := 0
	diskInfo := win.WindowsGetDiskInfo()
	for _, v := range diskInfo {
		diskTotal += v.DistUse.Total
	}
	info.Disk = diskInfo
	info.DiskTotal = fmt.Sprintf("%dMB", diskTotal)
	log.Println("磁盘信息, //磁盘总大小 MB = ", info.Disk, info.DiskTotal)
	// Docker 是否安装并运行
	dockerOK, dockerVersion := win.WindowsHaveDocker()
	if dockerOK {
		info.HasDocker = "true"
		info.DockerVersion = dockerVersion
	} else {
		info.HasDocker = "false"
		info.DockerVersion = ""
	}
	log.Println("Docker 状态 = ", info.HasDocker, info.DockerVersion)
	return info
}

func CMDReportHostInfo(ctx *protocol.HandlerCtx) {
	info := hostInfo()
	buf, err := protocol.GobEncoder(info)
	if err != nil {
		fmt.Println(err)
		return
	}
	err = ctx.Send(buf)
	if err != nil {
		log.Println("err = ", err)
	}
}

// SlaveProcessList 获取进程列表
func SlaveProcessList(ctx *protocol.HandlerCtx) {
	psList := win.GetProcessList(utils.Any2Int(string(ctx.Stream.Data)))
	log.Println("psList = ", psList)
	buf, err := protocol.DataEncoder(psList)
	if err != nil {
		fmt.Println(err)
	}
	err = ctx.Send(buf)
	if err != nil {
		fmt.Println(err)
	}
}

// SlaveENVList 获取环境变量
func SlaveENVList(ctx *protocol.HandlerCtx) {
	envs := os.Environ()
	buf, err := protocol.DataEncoder(envs)
	if err != nil {
		fmt.Println(err)
	}
	err = ctx.Send(buf)
	if err != nil {
		fmt.Println(err)
	}
}

// SlaveDiskInfo 磁盘信息
func SlaveDiskInfo(ctx *protocol.HandlerCtx) {
	data := win.WindowsGetDiskInfo()
	buf, err := protocol.DataEncoder(data)
	if err != nil {
		fmt.Println(err)
	}
	err = ctx.Send(buf)
	if err != nil {
		fmt.Println(err)
	}
}
