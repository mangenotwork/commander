package win

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

// ==========================================================
// Windows 系统 API 封装（纯 Go 实现）
//
// 说明：本文件替代原先的 cgo/头文件方案，直接通过 syscall 调用
// kernel32/user32 的导出函数，因此 slave_windows 不再需要 gcc。
// ==========================================================

var (
	modKernel32 = windows.NewLazySystemDLL("kernel32.dll")
	modUser32   = windows.NewLazySystemDLL("user32.dll")

	procGetSystemTimes       = modKernel32.NewProc("GetSystemTimes")
	procGlobalMemoryStatusEx = modKernel32.NewProc("GlobalMemoryStatusEx")
	procGetSystemInfo        = modKernel32.NewProc("GetSystemInfo")
	procGetTickCount64       = modKernel32.NewProc("GetTickCount64")
	procGetUserDefaultLangID = modKernel32.NewProc("GetUserDefaultLangID")
	procGetSystemPowerStatus = modKernel32.NewProc("GetSystemPowerStatus")
	procGetSystemMetrics     = modUser32.NewProc("GetSystemMetrics")
)

// winFiletime 对应 Windows FILETIME 结构
type winFiletime struct {
	LowDateTime  uint32
	HighDateTime uint32
}

func (f winFiletime) nanoseconds() uint64 {
	return uint64(f.HighDateTime)<<32 | uint64(f.LowDateTime)
}

// memoryStatusEx 对应 Windows MEMORYSTATUSEX 结构
type memoryStatusEx struct {
	Length               uint32
	MemoryLoad           uint32
	TotalPhys            uint64
	AvailPhys            uint64
	TotalPageFile        uint64
	AvailPageFile        uint64
	TotalVirtual         uint64
	AvailVirtual         uint64
	AvailExtendedVirtual uint64
}

// systemInfo 对应 Windows SYSTEM_INFO 结构（64 位布局）
type systemInfo struct {
	ProcessorArchitecture     uint16
	Reserved                  uint16
	PageSize                  uint32
	MinimumApplicationAddress uintptr
	MaximumApplicationAddress uintptr
	ActiveProcessorMask       uintptr
	NumberOfProcessors        uint32
	ProcessorType             uint32
	AllocationGranularity     uint32
	ProcessorLevel            uint16
	ProcessorRevision         uint16
}

// systemPowerStatus 对应 Windows SYSTEM_POWER_STATUS 结构
type systemPowerStatus struct {
	ACLineStatus        byte
	BatteryFlag         byte
	BatteryLifePercent  byte
	SystemStatusFlag    byte
	BatteryLifeTime     uint32
	BatteryFullLifeTime uint32
}

// getSystemTimes 读取系统空闲/内核/用户态累计时间
func getSystemTimes() (idle, kernel, user uint64) {
	var idleTime, kernelTime, userTime winFiletime
	ok, _, _ := procGetSystemTimes.Call(
		uintptr(unsafe.Pointer(&idleTime)),
		uintptr(unsafe.Pointer(&kernelTime)),
		uintptr(unsafe.Pointer(&userTime)),
	)
	if ok == 0 {
		return 0, 0, 0
	}
	return idleTime.nanoseconds(), kernelTime.nanoseconds(), userTime.nanoseconds()
}

// globalMemoryStatus 读取内存信息
func globalMemoryStatus() memoryStatusEx {
	mem := memoryStatusEx{Length: uint32(unsafe.Sizeof(memoryStatusEx{}))}
	ok, _, _ := procGlobalMemoryStatusEx.Call(uintptr(unsafe.Pointer(&mem)))
	if ok == 0 {
		return memoryStatusEx{}
	}
	return mem
}

// getNativeSystemInfo 读取底层硬件平台信息
func getNativeSystemInfo() systemInfo {
	info := systemInfo{}
	procGetSystemInfo.Call(uintptr(unsafe.Pointer(&info)))
	return info
}

// getTickCount64 返回系统启动至今的毫秒数
func getTickCount64() uint64 {
	ms, _, _ := procGetTickCount64.Call()
	return uint64(ms)
}

// getUserDefaultLangID 返回当前用户默认语言 ID
func getUserDefaultLangID() uint16 {
	id, _, _ := procGetUserDefaultLangID.Call()
	return uint16(id)
}

// getSystemPowerStatus 读取电源/电池状态
func getSystemPowerStatus() (systemPowerStatus, bool) {
	status := systemPowerStatus{}
	ok, _, _ := procGetSystemPowerStatus.Call(uintptr(unsafe.Pointer(&status)))
	return status, ok != 0
}

// getSystemMetrics 读取系统度量（如屏幕宽高）
func getSystemMetrics(index int) int {
	v, _, _ := procGetSystemMetrics.Call(uintptr(index))
	return int(int32(v))
}
