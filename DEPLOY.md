# Commander 部署与编译文档

> 本文档覆盖：Docker 部署（master / slave_linux / slave_windows 分别启动）、
> 各组件编译脚本（sh / bat）以及第一版两个编译 bug 的修复说明。
> 更详细的产品介绍见 [产品文档.md](./产品文档.md)。

## 目录

- [1. 组件与端口](#1-组件与端口)
- [2. Docker 部署](#2-docker-部署)
  - [2.1 构建镜像](#21-构建镜像)
  - [2.2 用 docker compose 启动 master + slave_linux](#22-用-docker-compose-启动-master--slave_linux)
  - [2.3 三个组件分别启动](#23-三个组件分别启动)
  - [2.4 slave_windows 的 Windows 容器部署](#24-slave_windows-的-windows-容器部署)
  - [2.5 配置、数据卷与容器隔离说明](#25-配置数据卷与容器隔离说明)
- [3. 本地编译](#3-本地编译)
- [4. 第一版编译 bug 修复说明](#4-第一版编译-bug-修复说明)
  - [4.1 slave_windows：missing go.sum entry](#41-slave_windowsmissing-gosum-entry)
  - [4.2 slave_linux：runtime/internal/sys redeclared](#42-slave_linuxruntimeinternalssys-redeclared)
- [5. 常见问题（FAQ）](#5-常见问题faq)

---

## 1. 组件与端口

Commander 采用 master / slave 架构，三端通讯使用自定义的 UDP + TCP 协议，
文件上传下载走 HTTP。

| 组件 | 运行平台 | 监听端口 | 说明 |
| --- | --- | --- | --- |
| master | Linux 容器 | `18888/tcp` | Web UI、HTTP API |
| | | `16666/udp` | 与 slave 通讯 |
| | | `17777/tcp` | TCP（预留端口，当前版本未使用） |
| slave_linux | Linux 容器 / 宿主机 | `18889/tcp` | 文件服务（master 上传/下载文件用） |
| slave_windows | Windows 容器 / 宿主机 | 无监听端口 | 主动通过 UDP 上报心跳与主机信息 |

slave 通过 `master.host:master.port`（UDP，默认 `16666`）连接 master，
并通过 `masterHttp`（HTTP，默认 `http://10.0.40.203:18888`）调用 master 的接口。

---

## 2. Docker 部署

### 2.1 构建镜像

三个组件各有一份 Dockerfile，构建上下文都是**仓库根目录**（因为要同时复制
`common/` 和各自模块目录，`replace ../common` 的模块布局必须保持）。

| 组件 | Dockerfile | 镜像名 |
| --- | --- | --- |
| master | `master/Dockerfile` | `commander/master:latest` |
| slave_linux | `slave_linux/Dockerfile` | `commander/slave_linux:latest` |
| slave_windows | `slave_windows/Dockerfile` | `commander/slave_windows:latest` |

推荐使用脚本（会自动做 Go 环境自检、设置 Go 代理、区分平台能力）：

```bash
# Linux / macOS / Git Bash
./build.sh docker                 # master + slave_linux（Windows 容器模式下再加 slave_windows）
./master/build.sh docker          # 只构建 master
./slave_linux/build.sh docker     # 只构建 slave_linux
```

```bat
:: Windows（cmd）
build.bat docker                  :: 按当前 Docker 引擎模式构建
master\build.bat docker           :: 只构建 master
```

也可以手工构建：

```bash
docker build -f master/Dockerfile       -t commander/master:latest .
docker build -f slave_linux/Dockerfile -t commander/slave_linux:latest .
# slave_windows 需先在 Windows 上编译出 dist/slave_windows/commander-slave-windows.exe
docker build -f slave_windows/Dockerfile -t commander/slave_windows:latest .
```

构建参数（可通过 `--build-arg` 或脚本环境变量指定）：

| 参数 | 默认值 | 说明 |
| --- | --- | --- |
| `GO_IMAGE` | `golang:1.25-bookworm` | 编译用 Go 基础镜像（镜像内是干净的 Go，可绕开宿主机 GOROOT 损坏问题） |
| `GOPROXY` | `https://goproxy.cn,direct` | Go 模块代理，国内网络建议保持默认 |
| `WINDOWS_BASE` | `mcr.microsoft.com/windows/servercore:ltsc2022` | 仅 slave_windows 镜像使用 |

> 注意：`slave_linux` 的 `linux/CPU_id.go` 使用 x86 内联汇编，镜像固定为
> `linux/amd64`；在 arm64 主机（Apple Silicon、Graviton 等）上构建需要 qemu
> 模拟（Docker Desktop 默认自带），否则请使用 x86_64 机器构建。

如果拉取 Docker Hub 很慢，可以先把 `GO_IMAGE` 换成自己的镜像仓库地址：

```bash
GO_IMAGE=registry.cn-hangzhou.aliyuncs.com/xxx/golang:1.25-bookworm ./master/build.sh docker
```

### 2.2 用 docker compose 启动 master + slave_linux

```bash
docker compose up -d --build
```

- 浏览器访问 `http://<宿主机IP>:18888`，首次使用在登录页注册账号；
- 配置默认打包在镜像里（`deploy/docker/*/configs.yaml`），修改配置后需要
  `docker compose up -d --build` 重建；也可以取消 compose 里 configs.yaml 挂载的
  注释，之后改文件 + `docker compose restart` 即可生效；
- master 的数据持久化在命名数据卷 `commander_master-data`，slave 的数据库与
  可执行文件仓库在 `commander_slave-linux-data`；
- slave_linux 配置默认指向 `10.0.40.203`；如果 master 与 slave 在同一 compose 网络，也可以把 `deploy/docker/slave_linux/configs.yaml` 的 `master.host` 改回服务名 `master`；
- slave_linux 默认挂载了宿主机的 `/var/run/docker.sock`，用于 Docker 管理功能；
  不需要时可以注释掉该项。

停止 / 查看日志：

```bash
docker compose down
docker compose logs -f master
docker compose logs -f slave_linux
```

### 2.3 三个组件分别启动

三个组件可以完全分机器、分容器部署，互不依赖 compose：

**master（Linux 容器）**

```bash
docker run -d --name commander-master --restart unless-stopped \
  -p 18888:18888/tcp -p 16666:16666/udp -p 17777:17777/tcp \
  -e TZ=Asia/Shanghai \
  -v commander-master-data:/data \
  -v "$PWD/deploy/docker/master/configs.yaml:/app/configs.yaml:ro" \
  commander/master:latest
```

**slave_linux（Linux 容器）**

```bash
docker run -d --name commander-slave-linux --restart unless-stopped \
  -p 18889:18889/tcp \
  -e TZ=Asia/Shanghai \
  -v commander-slave-linux-data:/data \
  -v /var/run/docker.sock:/var/run/docker.sock \
  -v "$PWD/deploy/docker/slave_linux/configs.yaml:/app/configs.yaml:ro" \
  commander/slave_linux:latest
```

注意：

- `deploy/docker/slave_linux/configs.yaml` 里 `master.host` 默认是 `10.0.40.203`，
  换机器/换网络时请按实际 master 地址调整；
- 发布 `18889/tcp`（或使用 host 网络），否则 master 无法回调 slave 的文件服务，
  页面上传/下载文件会失败；
- master 以 UDP 报文源 IP 识别 slave（见 `master/udp_server/run.go`），并经该 IP
  访问 slave 文件服务。同一台宿主机上通过 NAT/端口映射跑多个 slave 容器时，
  master 看到的都是宿主机同一个 IP，会互相覆盖，建议每个宿主机只跑一个 slave，
  slave 容器使用 host 网络或固定 IP，避免重建后 IP 变化被当成新设备。

**slave_windows（Windows 容器）**

见下一节，需要在 Windows 容器模式的 Docker 中运行。

> 独立容器部署时，三个容器需要能互相通信：
> slave 要能访问 master 的 `16666/udp` 和 `18888/tcp`；
> master 要能访问 slave_linux 的 `18889/tcp`（文件服务）。
> 跨主机部署请使用宿主网络或保证端口放通。

### 2.4 slave_windows 的 Windows 容器部署

slave_windows 的 `win/` 包使用 cgo 调用 Windows API，**无法在 Linux 容器里编译**，
因此采用“Windows 宿主机先编译，再打包进 Windows 容器”的方式：

```bat
:: 1) 在 Windows 宿主机上编译（需要 MinGW-w64 gcc，见第 3 节）
slave_windows\build.bat

:: 2) 构建 Windows 容器镜像（需 Docker Desktop 切换到 Windows containers）
slave_windows\build.bat docker
```

启动（镜像内已带默认配置）：

```bat
docker run -d --name commander-slave-windows --restart unless-stopped ^
  commander/slave_windows:latest
```

覆盖配置时注意：**Windows 容器不支持“单文件” bind mount（source 必须是目录）**，
请把配置目录挂进来并用 `-w` 切换工作目录（程序从当前工作目录读取 `configs.yaml`）：

```bat
docker run -d --name commander-slave-windows --restart unless-stopped ^
  -v C:\commander\config:C:\config:ro ^
  -w C:\config ^
  commander/slave_windows:latest
```

或使用 compose（同样需要 Windows 容器模式）：

```bat
docker compose -f docker-compose.windows.yml up -d --build
```

说明：

- 宿主要求：Windows Server 2019/2022 或 Windows 10/11 + Docker Desktop 的
  Windows containers 模式（必要时使用 Hyper-V 隔离）。Windows 容器镜像版本必须与
  宿主兼容：默认 `servercore:ltsc2022`；宿主是 Windows 10/2019 时可通过构建参数
  `WINDOWS_BASE` 换成 `ltsc2019`（`set WINDOWS_BASE=...` 后执行 build.bat），
  运行时加 `--isolation=hyperv` 也能让新旧版本兼容运行；
- 镜像内默认配置 `deploy/docker/slave_windows/configs.yaml`，master 地址为
  `10.0.40.203`；如果 master 实际地址不同，请修改 `master.host` / `masterHttp` 后
  重建镜像，或用上面的目录挂载方式覆盖配置；并确保能访问 `16666/udp`、`18888/tcp`；
- Windows 容器和 Linux 容器不能在同一 Docker 引擎里同时运行（Docker Desktop
  需要切换模式）；slave_windows 与 master 通常分属不同机器/引擎，通过
  master 发布到宿主机的 `16666/udp`、`18888/tcp` 通讯；
- Windows 容器默认 NAT 网络，无法像 Linux 的 host 模式那样直接共享宿主机命名空间，
  容器内采集到的是容器环境的数据；另外 Windows 下 Go 使用系统时区，
  `TZ` 环境变量对 Go 不生效，日志时间可能与宿主时区不同。

### 2.5 配置、数据卷与容器隔离说明

| 路径 | 所属镜像 | 说明 |
| --- | --- | --- |
| `/app/configs.yaml` | master / slave_linux | 启动配置，可挂载覆盖 |
| `C:\app\configs.yaml` | slave_windows | 镜像内置；Windows 容器不支持单文件挂载，覆盖配置请用目录挂载 + `-w`（见 2.4） |
| `/data` | master | 数据库 `master_db/`、可执行文件仓库、项目目录 |
| `/data` | slave_linux | 数据库、可执行文件仓库、项目文件、日志 |

- master 的 `views/`、`static/` 已打进镜像，无需额外挂载；
- Linux 容器默认 `TZ=Asia/Shanghai`；Windows 容器的时区取容器内系统设置，
  `TZ` 环境变量对 Go 不生效（见 2.4）；
- **slave_linux 容器化后的功能边界**：容器内的 `/proc`、进程、`docker` 都是容器
  自身的环境，不是宿主机环境。如果希望 slave 像宿主机 agent 一样工作，可以使用
  host 模式启动（仅 Linux）：

  ```bash
  docker run -d --name commander-slave-linux \
    --network host --pid host \
    -v /var/run/docker.sock:/var/run/docker.sock \
    -e TZ=Asia/Shanghai \
    -v "$PWD/deploy/docker/slave_linux/configs.yaml:/app/configs.yaml:ro" \
    -v /data:/data \
    commander/slave_linux:latest
  ```

  host 模式下 slave 不再使用容器网络，`master.host` 需要写 master 的真实 IP；
  需要操作宿主机文件时，按需增加 `-v /:/host` 之类的挂载并调整配置路径。

---

## 3. 本地编译

### 3.1 依赖

| 组件 | 依赖 | 说明 |
| --- | --- | --- |
| master | Go 1.21+（建议 1.25） | 纯 Go，无 cgo，可交叉编译 |
| slave_linux | Go 1.21+、gcc、Linux | `linux/CPU_id.go` 使用 cgo 内联汇编，只能 Linux/amd64 编译 |
| slave_windows | Go 1.21+、MinGW-w64 gcc、Windows | `win/*.go` 使用 cgo 调用 Windows API |

MinGW-w64 安装方式：

- Windows：安装 [MSYS2](https://www.msys2.org/)，执行
  `pacman -S mingw-w64-x86_64-gcc`，并把 `C:\msys64\mingw64\bin` **追加**到
  `PATH`（放在 Go 之前会覆盖 `go` 命令，改为命中 MSYS2 自带的 go）；也可以使用
  TDM-GCC / WinLibs；
- Linux/macOS 交叉编译 Windows exe：`sudo apt-get install -y gcc-mingw-w64-x86-64`
  （提供 `x86_64-w64-mingw32-gcc`）；**不要**用 Linux/macOS 本机的 `gcc` 去编译
  Windows 程序（`slave_windows/build.sh` 会拒绝这种用法）。

> **Windows 上没有安装/没有配置 gcc 时：**
>
> - 只运行已编译的 slave_windows：执行 `slave_windows\run.bat`（会直接运行
>   `dist\slave_windows\commander-slave-windows.exe`），运行阶段不需要 gcc；
> - 需要重新编译：`slave_windows\build.bat` / `run.bat rebuild` 会自动探测常见 MinGW
>   安装目录（包括未加入 PATH 的 MSYS2），找到后自动设置 `CC` 并补充 PATH；
> - 机器上确实没有 C 编译器：安装 MSYS2（`pacman -S mingw-w64-x86_64-gcc`）或 TDM-GCC，
>   也可在其它机器编译好后把 exe + `configs.yaml` 复制过来直接运行。
>
> 注意 `go env -w CGO_ENABLED=1` 是全局的：gcc 不在 PATH 时，`go run` 等 cgo 构建都会失败，
> 不需要时可用 `go env -w CGO_ENABLED=0` 恢复。

> 如果只是想在 Linux 上构建 slave_linux，最省事的是 `./slave_linux/build.sh docker`，
> 容器内自带干净的 Go 和 gcc。

### 3.2 编译脚本

每个组件目录下都有一对 `build.sh`（Linux/macOS/Git Bash）与 `build.bat`（Windows），
参数一致：`binary`（默认）、`docker`、`clean`、`help`。

| 脚本 | 默认行为 |
| --- | --- |
| `master/build.sh` / `master/build.bat` | 编译 master 二进制（sh 默认 linux/amd64，bat 默认 windows/amd64） |
| `slave_linux/build.sh` | 编译 slave_linux（linux/amd64 + cgo，需要 gcc） |
| `slave_linux/build.bat` | 默认 `docker`（Windows 上无法直接编译 Linux cgo 程序） |
| `slave_windows/build.sh` / `slave_windows/build.bat` | 交叉编译 `commander-slave-windows.exe`（需要 MinGW gcc） |
| `slave_windows/run.bat` | 一键运行：已有 exe 直接运行（无需 gcc），不存在时自动编译后再运行 |

根目录的 `build.sh` / `build.bat` 是一键入口：

```bash
./build.sh              # 依次编译三个组件
./build.sh docker       # 构建镜像
./build.sh master       # 只编译 master
./build.sh clean        # 清理 dist/
```

```bat
build.bat               :: 依次编译三个组件
build.bat docker        :: 按当前 Docker 引擎模式构建镜像
build.bat slave_windows docker
```

### 3.3 产物

| 脚本 | 产物 |
| --- | --- |
| master | `dist/master/commander-master`（或 `.exe`）+ `configs.yaml` + `views/` + `static/` |
| slave_linux | `dist/slave_linux/commander-slave-linux` + `configs.yaml` |
| slave_windows | `dist/slave_windows/commander-slave-windows.exe` + `configs.yaml` |

可执行文件运行时要和 `configs.yaml` 在同一目录（程序从当前工作目录读取
`configs.yaml`；master 还从当前目录读取 `views/`、`static/`，`build.sh`/`build.bat`
已自动把这两个目录复制到 `dist/master/`，直接在 `dist/master/` 目录运行即可）。

常用环境变量：

| 变量 | 作用 |
| --- | --- |
| `GOOS` / `GOARCH` / `CGO_ENABLED` / `CC` | 交叉编译参数 |
| `OUT_DIR` | 产物目录 |
| `TAG` / `IMAGE` | Docker 镜像 tag / 完整镜像名 |
| `GO_IMAGE` / `GOPROXY` | Docker 构建用 Go 镜像 / 模块代理 |
| `SKIP_GO_ENV_CHECK=1` | 跳过 Go 环境自检 |

---

## 4. 第一版编译 bug 修复说明

### 4.1 slave_windows：missing go.sum entry

**现象**

```
..\common\utils\jwt.go:11:2: missing go.sum entry for module providing package
github.com/dgrijalva/jwt-go (imported by github.com/mangenotwork/commander/common/utils)
```

**根因**

`slave_windows/go.mod` 通过 `replace` 指向 `../common`，`common/utils` 依赖
`github.com/dgrijalva/jwt-go`。`slave_windows/go.sum` 里只有该模块的 `/go.mod`
校验行，缺少模块内容的 `h1:` 校验行，Go 因此拒绝编译。

**修复**

在 `slave_windows/` 目录执行：

```bash
go mod tidy
```

`go.sum` 已补上：

```
github.com/dgrijalva/jwt-go v3.2.0+incompatible h1:7qlOGliEKZXTDg6OTjfoBKDXWrumCAMpl/TFQ4/5kLM=
```

之后 `go build` 不再报该错误。
如果以后再遇到同类问题，优先执行 `go mod tidy` 重新生成校验和；
清空模块缓存排查：`go clean -modcache`。

> 注意：slave_windows 使用 cgo，编译时还需要 MinGW-w64 gcc（见第 3 节），
> 否则会报 `build constraints exclude all Go files in .../win` 之类的错误。

**紧接着的第二处编译错误（已一并修复）**

go.sum 修好后，用新版 MinGW-w64（如 MSYS2 15.2，Windows 8+ SDK 头文件）编译仍会报：

```
win\info.go:103:16: a.Reserved1 undefined
    (type _Ctype_struct__SYSTEM_POWER_STATUS has no field or method Reserved1)
```

原因是 Windows 8 起 `SYSTEM_POWER_STATUS` 的第 4 个字段由 `Reserved1` 更名为
`SystemStatusFlag`，而 Go 代码直接引用了旧字段名。修复方式：

- `win/get_info.h` 新增 C 访问器 `GETSystemPowerStatusReserved1()`，按结构布局读取
  第 4 个字节，兼容新老头文件；
- `win/info.go` 改为调用该访问器；
- 同时修复 `win/cpu_info.h` 中 `char temp_processor_name[49]` 越界写
  （`temp_processor_name[49] = '\0'`），数组改为 50 字节。

修复后用 MSYS2 MinGW-w64 实测：`slave_windows\build.bat` 可以成功生成
`dist\slave_windows\commander-slave-windows.exe`。

### 4.2 slave_linux：runtime/internal/sys redeclared

**现象**

```
# runtime/internal/sys
/usr/local/go/src/runtime/internal/sys/intrinsics_common.go:9:5: len8tab redeclared in this block
        /usr/local/go/src/runtime/internal/sys/intrinsics.go:76:7: other declaration of len8tab
...
```

**根因（不是本项目代码的问题）**

这是 **Go 安装目录被“覆盖升级”且旧文件没有清理** 导致的。Go 1.21 起
`runtime/internal/sys/intrinsics.go` 已经把 `len8tab`、`Len64`、`OnesCount64`
等符号合并进一个文件，而旧版本留下的 `intrinsics_common.go` 仍在同一目录，
两个文件同时参与编译就出现 `redeclared in this block`。

常见触发方式：

```bash
# 错误做法：直接解压到已有 /usr/local/go 上，旧文件不会被删除
sudo tar -C /usr/local -xzf go1.25.0.linux-amd64.tar.gz
```

**修复（三选一）**

0. **一键修复（推荐）**：自动检测并备份旧 GOROOT、安装干净 Go、再次编译标准库验证：

   ```bash
   sudo bash scripts/fix_go_env.sh
   # 指定版本 / 国内镜像
   sudo GO_VERSION=1.25.0 GO_MIRROR=https://golang.google.cn/dl bash scripts/fix_go_env.sh
   ```

1. 使用仓库提供的干净安装脚本（会自动备份旧 GOROOT，再安装新版本）：

   ```bash
   sudo bash scripts/install_go.sh
   # 或指定版本 / 镜像
   sudo GO_VERSION=1.25.0 bash scripts/install_go.sh
   ```

2. 手工干净重装：

   ```bash
   sudo rm -rf /usr/local/go
   curl -LO https://go.dev/dl/go1.25.0.linux-amd64.tar.gz
   sudo tar -C /usr/local -xzf go1.25.0.linux-amd64.tar.gz
   ```

3. 使用项目 Docker 构建（镜像内使用固定、干净的 Go 版本，不受宿主机影响）：

   ```bash
   ./slave_linux/build.sh docker
   ```

   修复完成后可以直接运行（脚本内置 Go 环境自检与 gcc 检查）：

   ```bash
   cd slave_linux
   ./run.sh
   ```

**预防与自检**

- `scripts/check_go_env.sh` / `scripts/check_go_env.bat` 会检测：
  - `GOROOT/VERSION` 与 `go version` 是否一致；
  - 是否残留旧版 `intrinsics_common.go`（该专项检测适用于仍有
    `runtime/internal/sys` 的 Go 版本，约 1.21-1.24；Go 1.25+ 已把该包迁移到
    `internal/runtime/sys`，由下一项兜底）；
  - 实际执行 `go build std` 编译标准库验证；

  所有 `build.sh` / `build.bat` 在编译前都会自动执行该自检，发现问题会直接
  打印修复方法并终止，而不是抛出难以理解的 stdlib 编译错误；
- `scripts/install_go.sh` 默认下载官方包并校验包内 `VERSION`，会把旧的 GOROOT
  备份为 `go.bak.<时间戳>`；如需额外校验压缩包 SHA256（可从
  <https://go.dev/dl/> 查到），执行：

  ```bash
  sudo GO_VERSION=1.25.0 SHA256=<官方 sha256> bash scripts/install_go.sh
  ```

- 升级 Go 时务必先删除旧安装目录（或使用 `scripts/install_go.sh`）。

参考：[golang/go#60983](https://github.com/golang/go/issues/60983)

---

## 5. 常见问题（FAQ）

**Q: `docker compose up` 后访问不了 18888？**

检查宿主机防火墙是否放通 18888/tcp、16666/udp；容器内监听的是 `0.0.0.0`，
端口映射正确即可访问。

**Q: master 起来了，但 slave 一直显示离线？**

- 确认 slave 的 `configs.yaml` 中 `master.host` 指向 master 可达地址；
- slave 与 master 的 `master.port` 与 master 的 `udpServer.prod` 一致（默认 16666/udp）；
- 跨主机/跨容器时确认 UDP 16666 已发布或网络互通。

**Q: slave 页面里文件上传/下载失败？**

master 需要能访问 slave 的 `fileServer.port`（默认 `18889/tcp`），并保证
`fileServer.secret` 在 master 记录与 slave 配置中一致（由 slave 上报）。
以容器方式部署 slave_linux 时记得发布/开放 `18889/tcp`，且 master 以 UDP 源 IP
回调该端口（同一宿主机跑多个 slave 时注意 NAT/IP 身份问题，见 2.3）。

**Q: 编译 slave_windows 报 `build constraints exclude all Go files`？**

说明当前环境没有可用的 C 编译器（cgo 未启用）。Windows 上安装 MinGW-w64 gcc
（MSYS2 的 `mingw-w64-x86_64-gcc` 或 TDM-GCC/WinLibs）并保证 `gcc` 在 PATH 中，
或按第 3 节设置 `CC`。Linux/macOS 上需要 Windows 交叉编译器
`x86_64-w64-mingw32-gcc`（`gcc-mingw-w64-x86-64` 包），不能使用本机 gcc。

**Q: Windows 容器里挂载配置文件报错 / 配置不生效？**

Windows 容器 bind mount 的 source 必须是目录，不能直接把单个 `configs.yaml`
挂到 `C:\app\configs.yaml`。请挂载配置所在目录并用 `-w C:\config` 切换工作目录，
或修改 `deploy/docker/slave_windows/configs.yaml` 后重建镜像（见 2.4）。

**Q: slave 容器连不上 master / 地址解析失败？**

请确认 `deploy/docker/*/configs.yaml` 中的 `master.host` / `masterHttp` 与实际 master
地址一致（仓库默认 `10.0.40.203`）；跨主机/跨容器时确保可访问 master 的
`16666/udp`、`18888/tcp`，必要时改成宿主机局域网 IP 后重建镜像或挂载覆盖配置。

**Q: 在 Windows 上构建 slave_linux 镜像报 Docker 引擎类型不是 linux？**

Docker Desktop 需要切换到 **Linux containers** 模式；slave_linux 是 Linux
容器程序，不能构建/运行在 Windows 容器模式。

**Q: slave_windows 镜像构建报找不到 exe？**

先执行 `slave_windows\build.bat` 生成
`dist\slave_windows\commander-slave-windows.exe`，再执行
`slave_windows\build.bat docker`。
---

## 6. 安全策略与审计（第一阶段已实现）

master 的 `configs.yaml` 新增 `security` 段（未配置时使用默认值）：

| 配置项 | 默认值 | 说明 |
| --- | --- | --- |
| `passwordExpireDays` | 30 | 密码有效期（天），过期后登录只能进入修改密码页 |
| `loginFailLimit` | 5 | 同一 IP 连续登录失败阈值 |
| `lockMinutes` | 30 | 达到阈值后锁定 IP 的分钟数（写入数据库，重启不丢失） |
| `auditRetentionDays` | 90 | 审计记录保留天数，master 定时清理 |
| `trustedProxies` | `[]` | 可信代理 IP/CIDR；为空时仅当直连地址是本机/内网才信任 `X-Real-IP`/`X-Forwarded-For` |

示例：

```yaml
security:
  passwordExpireDays: 30
  loginFailLimit: 5
  lockMinutes: 30
  auditRetentionDays: 90
  trustedProxies: []
```

- **IP 白名单**：登录后在「设置 → IP 白名单」维护，支持单个 IP 与 CIDR；为空表示不启用，启用后仅白名单内的 IP 可登录，白名单 IP 不受暴力破解锁定限制。
- **暴力破解防护**：5 次失败锁定 30 分钟，锁定记录持久化在 `security` 表，到期自动解锁；白名单 IP 豁免。
- **操作与安全审计**：登录成功/失败、IP 锁定/解锁、密码修改、白名单变更、审计导出/清理等事件记录在 `operate` 表，可在「记录」页面分页查看、删除与导出 CSV。
- **使用文档**：新增 `/docs` 页面（未登录也可访问），覆盖产品介绍、快速开始、安全、服务器/Docker/项目、网关、转发、环境部署、Docker 部署 Commander 与 FAQ。

> 已有账号如果历史数据中没有密码修改时间，会在下一次登录成功时写入当前时间，并从该时间开始计算 30 天轮换周期，避免升级后被直接锁定。
