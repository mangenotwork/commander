package win

import (
	"fmt"
	"log"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unsafe"

	"github.com/mangenotwork/commander/common/cmd"
	"github.com/mangenotwork/commander/common/entity"
	"github.com/mangenotwork/commander/common/utils"
	"golang.org/x/sys/windows"
)

// RunMetrics 获取屏幕尺寸（宽）
func RunMetrics() string {
	return fmt.Sprintf("%d", getSystemMetrics(0))
}

// GetComputerName 获取计算机名称
func GetComputerName() string {
	name, err := windows.ComputerName()
	if err != nil || name == "" {
		if hostname, hErr := os.Hostname(); hErr == nil {
			return hostname
		}
		return "unknown"
	}
	return name
}

// GetEnvironment 获取计算机环境变量（如 PATH、USERPROFILE）
func GetEnvironment(input string) string {
	input = strings.Trim(strings.TrimSpace(input), "%")
	if input == "" {
		return ""
	}
	if value, ok := os.LookupEnv(input); ok {
		return value
	}
	return os.Getenv(input)
}

// GetSystemInfo 取得与底层硬件平台有关的信息（仅用于日志排查）
func GetSystemInfo() {
	info := getNativeSystemInfo()
	log.Println("ProcessorArchitecture = ", info.ProcessorArchitecture)
	log.Println("PageSize = ", info.PageSize)
	log.Println("MinimumApplicationAddress = ", info.MinimumApplicationAddress)
	log.Println("MaximumApplicationAddress = ", info.MaximumApplicationAddress)
	log.Println("ActiveProcessorMask = ", info.ActiveProcessorMask)
	log.Println("NumberOfProcessors = ", info.NumberOfProcessors)
	log.Println("ProcessorType = ", info.ProcessorType)
	log.Println("AllocationGranularity = ", info.AllocationGranularity)
	log.Println("ProcessorLevel = ", info.ProcessorLevel)
	log.Println("ProcessorRevision = ", info.ProcessorRevision)
}

// GETSystemPowerStatus 获取电源/电池状态（仅用于日志排查）
func GETSystemPowerStatus() {
	status, ok := getSystemPowerStatus()
	if !ok {
		log.Println("获取电源状态失败")
		return
	}
	log.Println("ACLineStatus = ", status.ACLineStatus)
	log.Println("BatteryFlag = ", status.BatteryFlag)
	log.Println("BatteryLifePercent = ", status.BatteryLifePercent)
	log.Println("SystemStatusFlag = ", status.SystemStatusFlag)
	log.Println("BatteryLifeTime = ", status.BatteryLifeTime)
	log.Println("BatteryFullLifeTime = ", status.BatteryFullLifeTime)
}

// GETTickCount 获取自 Windows 启动以来的毫秒数
func GETTickCount() {
	log.Println(getTickCount64())
}

// WindowsGetUserDefaultLangID 获取当前用户默认语言 ID
func WindowsGetUserDefaultLangID() {
	log.Println(getUserDefaultLangID())
}

// WindowsGetOsInfo 获取 Windows 系统名称、版本号与 build 号
func WindowsGetOsInfo() string {
	const currentVersion = `SOFTWARE\Microsoft\Windows NT\CurrentVersion`
	productName := regString(currentVersion, "ProductName")
	build := regString(currentVersion, "CurrentBuild")
	if build == "" {
		build = regString(currentVersion, "CurrentBuildNumber")
	}

	version := ""
	if major, ok := regDWORD(currentVersion, "CurrentMajorVersionNumber"); ok {
		minor, _ := regDWORD(currentVersion, "CurrentMinorVersionNumber")
		version = fmt.Sprintf("%d.%d", major, minor)
	}
	if version == "" {
		version = regString(currentVersion, "CurrentVersion")
	}
	if productName == "" {
		productName = "Windows"
	}
	// Windows 11 的内部版本号仍以 10.0 开头，注册表 ProductName 也可能保留 "Windows 10"，
	// 这里按 build 号做一次名称修正，便于展示。
	if buildNum, err := strconv.Atoi(strings.TrimSpace(build)); err == nil && buildNum >= 22000 {
		productName = strings.Replace(productName, "Windows 10", "Windows 11", 1)
	}
	if build == "" {
		if version == "" {
			return productName
		}
		return fmt.Sprintf("%s (%s)", productName, version)
	}
	if version == "" {
		return fmt.Sprintf("%s build:%s", productName, build)
	}
	return fmt.Sprintf("%s (%s) build:%s", productName, version, build)
}

// WindowsGetMemoryInfo 获取内存信息（单位 MB）
func WindowsGetMemoryInfo() *entity.MemInfo {
	mem := globalMemoryStatus()
	memTotal := int64(mem.TotalPhys / 1024 / 1024)
	memFree := int64(mem.AvailPhys / 1024 / 1024)
	return &entity.MemInfo{
		MemTotal: memTotal,
		MemUsed:  memTotal - memFree,
		MemFree:  memFree,
	}
}

// WindowsGetMemoryTotal 获取系统内存总大小
func WindowsGetMemoryTotal() string {
	mem := globalMemoryStatus()
	return fmt.Sprintf("%dMB", int(mem.TotalPhys/1024/1024))
}

// WindowsGetProcMemInfo 获取性能采集结构需要的内存信息（单位 MB）
func WindowsGetProcMemInfo() *entity.ProcMemInfo {
	mem := globalMemoryStatus()
	total := int64(mem.TotalPhys / 1024 / 1024)
	free := int64(mem.AvailPhys / 1024 / 1024)
	return &entity.ProcMemInfo{
		MemTotal: total,
		MemUsed:  total - free,
		MemFree:  free,
	}
}

// WindowsHaveDocker 检查本机是否安装并运行 Docker。
// 返回 true 时第二个返回值为 Docker Server 版本。
func WindowsHaveDocker() (bool, string) {
	dockerExe, err := exec.LookPath("docker")
	if err != nil {
		// 服务/计划任务环境可能没有继承用户 PATH，补充检查 Docker Desktop 常见安装位置
		candidates := []string{
			`C:\Program Files\Docker\Docker\resources\bin\docker.exe`,
			`C:\Program Files\Docker\docker.exe`,
		}
		for _, p := range candidates {
			if _, statErr := os.Stat(p); statErr == nil {
				dockerExe = p
				break
			}
		}
	}
	if dockerExe == "" {
		return false, ""
	}
	out := strings.TrimSpace(cmd.WindowsSendCommand([]string{dockerExe, "version", "--format", "{{.Server.Version}}"}))
	if out == "" || strings.Contains(out, "<no value>") || strings.Contains(strings.ToLower(out), "error") || strings.Contains(out, "{{") {
		return false, ""
	}
	return true, out
}

// GetBaseBoardID 获取主板/整机序列号：
// 优先 wmic；Windows 11 等已移除 wmic 的环境回退到注册表 BIOS 信息。
func GetBaseBoardID() string {
	if _, err := exec.LookPath("wmic"); err == nil {
		out := cmd.WindowsSendCommand([]string{"wmic", "baseboard", "get", "serialnumber"})
		for _, line := range strings.Split(strings.ReplaceAll(out, "\r", ""), "\n") {
			line = strings.TrimSpace(line)
			if line == "" || strings.EqualFold(line, "SerialNumber") {
				continue
			}
			return line
		}
	}
	const biosPath = `HARDWARE\DESCRIPTION\System\BIOS`
	for _, name := range []string{"SystemSerialNumber", "BaseBoardProduct", "SystemProductName"} {
		if v := regString(biosPath, name); v != "" {
			return v
		}
	}
	return ""
}

// RunNetstatE 执行 netstat -e，返回接收字节和发送字节
func RunNetstatE() (input int64, output int64) {
	input, output = 0, 0
	rStr := cmd.WindowsSendCommand([]string{"netstat", "-e"})
	reg := regexp.MustCompile(`[0-9]+`)
	sList := reg.FindAllString(rStr, -1)
	if len(sList) >= 2 {
		input = utils.Str2Int64(sList[0])
		output = utils.Str2Int64(sList[1])
	}
	return
}

// GetNetIOFromCMD 采集网络带宽（通过 netstat -e）
func GetNetIOFromCMD() (networks []*entity.NetWorkIO) {
	t1 := time.Now().UnixNano()
	input1, output1 := RunNetstatE()
	time.Sleep(500 * time.Millisecond)
	t2 := time.Now().UnixNano()
	input2, output2 := RunNetstatE()
	t := (t2 - t1) / 1000 / 1000
	if t <= 0 {
		t = 1
	}
	input := input2 - input1
	output := output2 - output1
	inputMS := ((float32(input) / 1024) / float32(t)) * 1000
	outputMS := ((float32(output) / 1024) / float32(t)) * 1000

	networks = append(networks, &entity.NetWorkIO{
		Name: "网络",
		Tx:   outputMS,
		Rx:   inputMS,
	})
	return
}

// GetTcpConnCount 获取有效连接数（通过 netstat -an）
func GetTcpConnCount() int {
	rStr := cmd.WindowsSendCommand([]string{"cmd", "/c", "netstat -an"})
	count := 0
	for _, v := range strings.Split(rStr, "\n") {
		if strings.Contains(v, "ESTABLISHED") {
			count++
		}
	}
	return count
}

// GetWindowsPIDInfo 获取 Windows 进程 PID 与进程名列表（Toolhelp32，纯 Go）
func GetWindowsPIDInfo() (count int, pidList []string) {
	snapshot, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		log.Println("CreateToolhelp32Snapshot error: ", err)
		return 0, nil
	}
	defer windows.CloseHandle(snapshot)

	entry := windows.ProcessEntry32{}
	entry.Size = uint32(unsafe.Sizeof(entry))
	if err := windows.Process32First(snapshot, &entry); err != nil {
		log.Println("Process32First error: ", err)
		return 0, nil
	}
	for {
		pidList = append(pidList, fmt.Sprintf("%d:%s", entry.ProcessID, windows.UTF16ToString(entry.ExeFile[:])))
		if err := windows.Process32Next(snapshot, &entry); err != nil {
			break
		}
	}
	count = len(pidList)
	return
}

// GetProcessList 获取进程列表（每页 100 个）
func GetProcessList(pg int) (pBaseInfo []*entity.ProcessBaseInfo) {
	if pg < 1 {
		pg = 1
	}
	data := make([]*entity.ProcessBaseInfo, 0)
	_, pidList := GetWindowsPIDInfo()
	start := (pg - 1) * 100
	end := pg * 100
	for i, v := range pidList {
		if i < start || i >= end {
			continue
		}
		vList := strings.SplitN(v, ":", 2)
		if len(vList) < 2 {
			continue
		}
		data = append(data, &entity.ProcessBaseInfo{
			PID:   vList[0],
			PName: vList[1],
		})
	}
	return data
}
