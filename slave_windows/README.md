# slave_windows（Windows 节点）

Commander 的 Windows slave 程序，负责采集 Windows 主机信息（系统、CPU、内存、磁盘、进程等）并通过 UDP 上报给 master。

> **从本版本开始，slave_windows 已改为纯 Go 实现**：
> - 不再使用 cgo，也不再依赖 gcc / MinGW-w64；
> - `go build`、`go run`、`slave_windows/build.*`、`run.bat` 均可直接使用；
> - 也可以在 Linux/macOS 上交叉编译出 Windows exe（`CGO_ENABLED=0`）；
> - 原 `win/*.h` 头文件已删除，Windows API 通过 `golang.org/x/sys/windows` + registry + 标准库 syscall 调用。

## 快速运行

```bat
cd slave_windows
run.bat
```

- 优先直接运行 `dist\slave_windows\commander-slave-windows.exe`；
- 若尚未编译或需要重新编译，会自动调用 `build.bat`（纯 Go，无需 gcc）然后再运行；
- 运行前请确认 `configs.yaml` 中的 master 地址与端口可访问。

## 编译

```bat
:: 只编译
build.bat

:: 重新编译并运行
run.bat rebuild

:: 清理
build.bat clean
```

Linux / Git Bash：

```bash
./build.sh            # 交叉编译 Windows exe（CGO_ENABLED=0）
./build.sh clean
```

产物：`../dist/slave_windows/commander-slave-windows.exe` + `configs.yaml`。

## 配置

`configs.yaml` 示例：

```yaml
master:
  host: 10.0.40.203
  port: 16666

masterHttp: "http://10.0.40.203:18888"
```

## 实现说明 / 注意事项

- **上报周期**：心跳/性能数据每 5 秒一次；主机信息每 30 秒一次（master 重启后 slave 会自动重新注册，无需重启 slave）；
- **主机信息**：CPU 名称/厂商通过注册表读取；CPU 唯一标识优先 `wmic` 的 `ProcessorId`，Windows 11 等已移除 wmic 的环境自动退化为注册表 `MachineGuid`；
- **CPU 使用率**：通过 `GetSystemTimes` 两次采样计算；
- **内存/磁盘/屏幕/电源/进程**：全部使用 `golang.org/x/sys/windows` 与 kernel32/user32 API（进程列表用 Toolhelp32 快照）；
- **主板序列号**：优先 `wmic`，不可用时回退注册表 BIOS 信息；
- 上报数据的字段与原来保持一致，master 侧无需改动。

## 旧文档说明

仓库根目录的 `README.md` / `DEPLOY.md` 中仍保留“slave_windows 需要 MinGW gcc”的旧描述（按本次任务要求，改动只在 `slave_windows/` 内进行）；以本目录说明为准，后续可再统一更新根文档。
