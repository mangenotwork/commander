package win

import (
	"fmt"
	"strings"

	"github.com/mangenotwork/commander/common/entity"
	"golang.org/x/sys/windows"
)

// DiskType 磁盘类型枚举（键与 Windows GetDriveType 返回值一致）
var DiskType = map[int]string{
	windows.DRIVE_UNKNOWN:     "未知磁盘",
	windows.DRIVE_NO_ROOT_DIR: "路径无效",
	windows.DRIVE_REMOVABLE:   "可移动磁盘",
	windows.DRIVE_FIXED:       "固定磁盘",
	windows.DRIVE_REMOTE:      "网络磁盘",
	windows.DRIVE_CDROM:       "光驱",
	windows.DRIVE_RAMDISK:     "内存映射盘",
}

// windowsGetDiskCount 返回逻辑盘数量
func windowsGetDiskCount() int {
	mask, err := windows.GetLogicalDrives()
	if err != nil {
		return 0
	}
	count := 0
	for i := 0; i < 26; i++ {
		if mask&(1<<uint(i)) != 0 {
			count++
		}
	}
	return count
}

// WindowsGetDiskCount 返回磁盘数量
func WindowsGetDiskCount() int {
	return windowsGetDiskCount()
}

// windowsGetDiskNameList 返回逻辑盘名称列表，例如 ["C:", "D:"]
func windowsGetDiskNameList() []string {
	mask, err := windows.GetLogicalDrives()
	if err != nil {
		return nil
	}
	list := make([]string, 0, 8)
	for i := 0; i < 26; i++ {
		if mask&(1<<uint(i)) == 0 {
			continue
		}
		list = append(list, fmt.Sprintf("%c:", 'A'+i))
	}
	return list
}

// WindowsGetDiskNameList 返回磁盘名称列表
func WindowsGetDiskNameList() []string {
	return windowsGetDiskNameList()
}

// rootPath 补全为 "C:\" 形式的根路径
func rootPath(diskName string) string {
	if !strings.HasSuffix(diskName, `\`) {
		return diskName + `\`
	}
	return diskName
}

// WindowsGetDiskType 根据磁盘名称获取磁盘类型
func WindowsGetDiskType(diskName string) string {
	ptr, err := windows.UTF16PtrFromString(rootPath(diskName))
	if err != nil {
		return DiskType[windows.DRIVE_UNKNOWN]
	}
	driveType := windows.GetDriveType(ptr)
	if name, ok := DiskType[int(driveType)]; ok {
		return name
	}
	return DiskType[windows.DRIVE_UNKNOWN]
}

// WindowsGetDiskUse 根据磁盘名称获取容量与使用率（单位 MB）
func WindowsGetDiskUse(diskName string) (diskUse *entity.DiskUseInfo) {
	diskUse = &entity.DiskUseInfo{}
	ptr, err := windows.UTF16PtrFromString(rootPath(diskName))
	if err != nil {
		return
	}
	var freeToCaller, totalBytes, totalFreeBytes uint64
	if err := windows.GetDiskFreeSpaceEx(ptr, &freeToCaller, &totalBytes, &totalFreeBytes); err != nil {
		return
	}
	if totalBytes == 0 {
		return
	}
	diskUse.Total = int(totalBytes / 1024 / 1024)
	diskUse.Free = int(totalFreeBytes / 1024 / 1024)
	if diskUse.Total > 0 {
		diskUse.Rate = float32(100) - (float32(diskUse.Free)/float32(diskUse.Total))*float32(100)
	}
	return
}

// WindowsGetDiskInfo 返回磁盘整体信息
func WindowsGetDiskInfo() (datas []*entity.DiskInfo) {
	datas = make([]*entity.DiskInfo, 0)
	for _, v := range windowsGetDiskNameList() {
		diskUse := WindowsGetDiskUse(v)
		datas = append(datas, &entity.DiskInfo{
			DiskName:    v,
			DistType:    WindowsGetDiskType(v),
			DistTotalMB: fmt.Sprintf("%d MB", diskUse.Total),
			DistUse:     diskUse,
		})
	}
	return
}
