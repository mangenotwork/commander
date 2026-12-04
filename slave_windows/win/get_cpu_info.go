package win

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/mangenotwork/commander/common/cmd"
	"golang.org/x/sys/windows/registry"
)

// cpuRegistryPath CPU 信息在注册表中的位置
const cpuRegistryPath = `HARDWARE\DESCRIPTION\System\CentralProcessor\0`

// regString 读取注册表字符串值（不存在时返回空字符串）
func regString(path, name string) string {
	key, err := registry.OpenKey(registry.LOCAL_MACHINE, path, registry.READ)
	if err != nil {
		return ""
	}
	defer key.Close()
	value, _, err := key.GetStringValue(name)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(value)
}

// regDWORD 读取注册表 DWORD 值
func regDWORD(path, name string) (uint32, bool) {
	key, err := registry.OpenKey(registry.LOCAL_MACHINE, path, registry.READ)
	if err != nil {
		return 0, false
	}
	defer key.Close()
	value, _, err := key.GetIntegerValue(name)
	if err != nil {
		return 0, false
	}
	return uint32(value), true
}

// wmicAvailable wmic 是否可用（Windows 11 部分版本已移除 wmic）
func wmicAvailable() bool {
	_, err := exec.LookPath("wmic")
	return err == nil
}

// wmicValue 执行 wmic 命令并解析 key=value 形式的输出
func wmicValue(args []string, key string) string {
	out := cmd.WindowsSendCommand(args)
	for _, line := range strings.Split(strings.ReplaceAll(out, "\r", ""), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, key+"=") {
			return strings.TrimSpace(strings.TrimPrefix(line, key+"="))
		}
	}
	return ""
}

// GetCpuVendorId 获取 CPU 厂商 ID（纯 Go：优先注册表，其次根据型号推断）
func GetCpuVendorId() string {
	if v := regString(cpuRegistryPath, "VendorIdentifier"); v != "" {
		return v
	}
	name := strings.ToLower(GetCpuName())
	switch {
	case strings.Contains(name, "intel"):
		return "GenuineIntel"
	case strings.Contains(name, "amd"):
		return "AuthenticAMD"
	}
	return "Unknown"
}

// GetCpuVendorId1 兼容旧接口
func GetCpuVendorId1() string {
	return GetCpuVendorId()
}

// GetCpuVendorId2 兼容旧接口
func GetCpuVendorId2() string {
	return GetCpuVendorId()
}

// GetCpuId 获取 CPU 唯一标识：
// 优先使用 wmic 的 ProcessorId；没有 wmic 时退化为 Windows 的 MachineGuid。
func GetCpuId() string {
	if wmicAvailable() {
		if v := wmicValue([]string{"wmic", "cpu", "get", "ProcessorId", "/value"}, "ProcessorId"); v != "" {
			return strings.ToUpper(v)
		}
	}
	if v := regString(`SOFTWARE\Microsoft\Cryptography`, "MachineGuid"); v != "" {
		return v
	}
	if v := regString(cpuRegistryPath, "Identifier"); v != "" {
		return v
	}
	return "unknown-cpu-id"
}

// GetCpuName 获取 CPU 名称（纯 Go：注册表 ProcessorNameString）
func GetCpuName() string {
	if v := regString(cpuRegistryPath, "ProcessorNameString"); v != "" {
		return v
	}
	if v := strings.TrimSpace(os.Getenv("PROCESSOR_IDENTIFIER")); v != "" {
		return v
	}
	return "Unknown CPU"
}

// GetCPUUse 获取 CPU 使用率（%）：通过两次 GetSystemTimes 采样计算
func GetCPUUse() int {
	idle1, kernel1, user1 := getSystemTimes()
	if idle1 == 0 && kernel1 == 0 && user1 == 0 {
		return 0
	}
	time.Sleep(500 * time.Millisecond)
	idle2, kernel2, user2 := getSystemTimes()

	idleDelta := idle2 - idle1
	totalDelta := (kernel2 - kernel1) + (user2 - user1)
	if totalDelta == 0 {
		return 0
	}
	usage := 100 - int(idleDelta*100/totalDelta)
	if usage < 0 {
		usage = 0
	}
	if usage > 100 {
		usage = 100
	}
	return usage
}

// CPUUsageString 便于日志输出
func CPUUsageString() string {
	return fmt.Sprintf("%d%%", GetCPUUse())
}
