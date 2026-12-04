# ManGe Commander（指挥官）

> 轻量级、开箱即用的 DevOps / 服务器管理平台：一台 master + N 台 slave，用 Web 界面统一管理 Docker、可执行文件、主机监控、项目网关与网络转发。
>
> 单文件二进制 + 内嵌数据库 + 本地化前端资源，**无需 MySQL / Redis / Node.js**，适合个人开发者、小团队和内网环境。

[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](LICENSE)
![Go](https://img.shields.io/badge/Go-1.21%2B-00ADD8?logo=go)
![Docker](https://img.shields.io/badge/Docker-supported-2496ED?logo=docker)
![Status](https://img.shields.io/badge/status-0.x%20beta-orange)

---

## 目录

- [项目现状](#项目现状)
- [解决的痛点与方案](#解决的痛点与方案)
- [核心功能](#核心功能)
- [界面截图](#界面截图)
- [架构设计](#架构设计)
- [技术栈](#技术栈)
- [快速开始](#快速开始)
- [配置说明](#配置说明)
- [安全机制](#安全机制)
- [目录结构](#目录结构)
- [使用场景](#使用场景)
- [不足之处与已知限制](#不足之处与已知限制)
- [路线图](#路线图)
- [贡献指南](#贡献指南)
- [License](#license)

---

## 项目现状

Commander 目前是 **0.x 开发阶段**的单体小型平台，代码量小、部署简单，适合：

- 想用一个轻量工具替代「Portainer + 监控脚本 + SSH 批量操作 + 一堆手写 systemd」的个人/小团队；
- 有一批内网 Linux/Windows 服务器或云主机需要统一管理，但不想引入 K8s、Jenkins、Prometheus 全套体系；
- 希望数据完全留在自己手里，不依赖外部数据库和 SaaS。

它**不是** Kubernetes 替代品，也不是大规模多租户平台，定位详见[不足之处](#不足之处与已知限制)。

## 解决的痛点与方案

日常运维里常见的麻烦：

| 痛点 | Commander 的做法 |
| --- | --- |
| 多台服务器、多个 Docker 项目来回 SSH，操作分散 | master 统一 Web 面板，按主机切换，slave 自动上报在线状态与主机信息 |
| 每个项目一套部署脚本，重复劳动 | 项目化管理 Docker 项目（副本数、镜像更新、启停、日志）与可执行文件项目（上传、部署、启停、日志） |
| 服务器性能、进程、端口、磁盘没有统一视图 | slave 采集 CPU/内存/磁盘/网络/连接数，master 汇总展示并提供实时监控页 |
| 轻量反向代理/端口转发配置繁琐 | 项目网关（L4 TCP 转发 + 负载均衡）+ 网络转发（HTTP/S 代理、SOCKS5、TCP 转发） |
| 运维工具依赖一堆第三方组件，部署成本高 | **单二进制 + 嵌入式 boltdb + 本地静态前端**，无需 MySQL/Redis/Node.js；同时提供 Docker 镜像 |
| 公网暴露管理面板后的登录安全 | 密码定期轮换、IP 白名单、登录失败锁定、操作/安全审计 |

核心思路是 **「master 控制面 + slave 数据面」**：

- master 只负责页面、API、任务下发、数据持久化与监控汇总；
- slave 部署在每台受管主机上，负责真正执行（Docker、系统命令、文件、网关、转发）；
- 两者通过自定义 UDP/TCP 协议通讯，文件传输走 HTTP，master 不需要 SSH 到 slave。

## 核心功能

### 主机与监控

- 主机概览：主机名、系统版本、架构、CPU 型号/核心数、内存、磁盘、Docker 版本、运行时长；
- 性能监控：CPU、内存、磁盘使用率，网络 IO，TCP 连接数，按时间维度保留并自动降采样清理；
- 进程管理：进程列表、详情、结束进程；
- 端口/环境变量/hosts：查看端口占用、环境变量，在线修改 hosts；
- 在线终端：基于 WebSocket 的 Web TTY（由 master 建立到目标主机的 SSH 连接）。

### Docker 管理

- 查看 Docker 信息、镜像列表、容器列表；
- 拉取镜像、创建/部署容器（端口、挂载、环境变量、副本等）；
- 容器停止/重启/暂停/重命名/删除/删除镜像；
- 容器日志、容器内进程、容器实时性能监控（CPU/内存曲线）。

### 项目与部署

- **Docker 项目**：项目化管理容器，支持更新镜像、修改副本数量、部署/重启；
- **可执行文件项目**：上传单个可执行文件或压缩包，部署到指定 slave，启动/停止/重启，查看日志，在线查看/修改配置；
- 支持任务与操作记录，部署操作可追溯。

### 网关与网络转发

- **项目网关（L4）**：为项目容器提供 TCP 转发与负载均衡，基于 SO_REUSEPORT 多监听与连接池，当前以随机模式为主，轮询/健康检查等能力在完善中；
- **网络转发**：HTTP/HTTPS 代理、SOCKS5 代理、TCP 端口转发，规则持久化并支持启停；
- UDP 转发、网关健康检查/限流等能力在后续版本完善。

### 环境部署

- 「软件部署」页面：对目标 Linux 主机一键安装/卸载 Docker、Nginx（apt/yum）；
- 后续支持：一键安装 Docker（含 Compose）并用容器方式部署 Commander 自身。

### 安全与审计

- 密码定期轮换（默认 30 天，过期强制改密）；
- IP 白名单（支持 CIDR，白名单 IP 豁免登录锁定）；
- 暴力登录防护（同一 IP 5 次失败锁定 30 分钟，持久化，重启不丢）；
- 操作与安全审计（登录/锁定/改密/白名单/业务操作），支持分页、删除、CSV 导出，默认保留 90 天。

### 使用文档

- 内置 `/docs` 在线使用文档页（无需登录），覆盖快速开始、安全、主机、Docker、项目、网关、转发、环境部署、Docker 部署与 FAQ。

## 界面截图

> 截图来自早期 v0.3 版本，当前 UI 已统一整理样式与静态资源（整体风格保持一致）。

| 首页 | 登录 |
| --- | --- |
| ![首页](img/首页20221024_2.png) | ![登录](img/mange_commander登录.png) |

| Docker 容器 | 项目管理 |
| --- | --- |
| ![Docker](img/Docker20221024_1.png) | ![项目](img/Project20221024.png) |

| 主机监控 | 项目网关 |
| --- | --- |
| ![监控](img/SlaveMonitor20221024.png) | ![网关](img/mange_commander网关.png) |

更多截图见 [img/](img/)。

## 架构设计

系统采用 master/slave 架构，master 一对多管理 slave：

```
                    ┌──────────────────────────────┐
   Browser  ──────▶ │            master            │
   (HTTP/WS)        │  Web UI / HTTP API / 审计    │
                    │  嵌入式 boltdb 持久化        │
                    └───────────┬──────────────────┘
                        UDP + TCP（任务/心跳/数据）
              ┌─────────────────┴─────────────────┐
              ▼                                   ▼
      ┌───────────────┐                   ┌───────────────┐
      │ slave_linux   │                   │ slave_windows │
      │ Docker/系统/  │                   │ 主机信息采集  │
      │ 网关/转发/文件│                   │ （cgo）       │
      └───────────────┘                   └───────────────┘
```

> 架构示意：[img/mange_commander功能架构图.png](img/mange_commander功能架构图.png)、
> 网关示意：[img/mange_commander网关.png](img/mange_commander网关.png)

| 组件 | 运行平台 | 默认端口 | 职责 |
| --- | --- | --- | --- |
| `master` | Linux / Docker | `18888/tcp`（Web/API）、`16666/udp`（slave 通讯）、`17777/tcp`（预留） | 控制面：页面、API、任务下发、数据汇总 |
| `slave_linux` | Linux / Docker | `18889/tcp`（文件服务） | 数据面：主机采集、Docker、文件、网关、转发 |
| `slave_windows` | Windows / Windows 容器 | 无监听端口（主动 UDP 上报） | Windows 主机信息采集（cgo） |

- master 与 slave 之间使用自研的 UDP + TCP 协议；文件上传/下载走 HTTP；
- master 通过 UDP 源地址识别 slave，回调 slave 的 HTTP 文件服务（因此 slave 文件服务端口需互通）；
- 数据默认保存在 master 本地的 boltdb 文件中，**无需任何第三方数据库**。

> 常规主机/Docker/文件任务通过 UDP/TCP + HTTP 完成，不要求 master 提前配置到 slave 的 SSH；
> 只有「在线终端」功能由 master 建立到目标主机的 SSH 连接。

## 技术栈

| 层 | 选型 | 说明 |
| --- | --- | --- |
| 后端 | Go 1.21+（开发使用 1.25） | 单二进制部署，交叉编译简单 |
| Web 框架 | [Gin](https://github.com/gin-gonic/gin) 1.8 | HTTP API 与页面渲染 |
| WebSocket | gorilla/websocket | 在线终端、日志实时推送、通知 |
| 数据库 | [boltdb/bolt](https://github.com/boltdb/bolt) | 嵌入式 KV 数据库，单文件持久化 |
| Docker | Docker SDK for Go | 不依赖宿主机 docker CLI |
| 前端 | Bootstrap 3 + Vue 2 + jQuery + ECharts | 已本地化到 `master/static/`，不依赖 Node.js/外部 CDN |
| 模板 | Go html/template + Gin | 服务端渲染，无需前端构建 |
| 认证 | JWT（Cookie） | 单管理员账号 |

## 快速开始

### 环境要求

> 本仓库按 Go module 布局组织，模块路径为 `github.com/mangenotwork/commander/{common,master,slave_linux,slave_windows}`，
> 子模块通过 `replace ../common` 关联；克隆后按当前目录结构即可直接构建。

- Master：Go 1.21+（建议 1.25）；Linux/amd64 或 Docker；
- slave_linux：Linux/amd64 + gcc（`linux/CPU_id.go` 使用 cgo 内联汇编）；
- slave_windows：Windows/amd64 + MinGW-w64 gcc（`win/*.go` 使用 cgo 调用 Windows API）。

### 方式一：源码编译（推荐先看 [DEPLOY.md](DEPLOY.md)）

```bash
# 一键编译三个组件，产物在 dist/ 目录
./build.sh

# 只编译 master
./master/build.sh

# 构建 Docker 镜像（master + slave_linux；Windows 容器模式下再加 slave_windows）
./build.sh docker
```

Windows：

```bat
build.bat
build.bat docker
slave_windows\build.bat
```

编译前各脚本会自动做 Go 环境自检（检测 Go 安装残留/版本混杂问题），首次编译会自动下载依赖。

### 方式二：Docker Compose（master + slave_linux）

```bash
docker compose up -d --build
# 浏览器访问 http://<宿主机IP>:18888，首次进入注册管理员账号
```

- 配置模板在 [`deploy/docker/`](deploy/docker/)；
- master 数据持久化在命名卷 `commander_master-data`，slave 在 `commander_slave-linux-data`；
- slave_linux 默认挂载 `/var/run/docker.sock` 以管理宿主机 Docker；
- 三个组件也可以完全分开、分机器部署，命令见 [DEPLOY.md](DEPLOY.md#23-三个组件分别启动)。

### 方式三：本地源码运行

```bash
# master（先按需修改 master/configs.yaml 中的路径与端口）
cd master && go run .

# slave_linux（修改 slave_linux/configs.yaml 中的 master 地址）
cd slave_linux && go run .
```

首次访问 `http://<master>:18888/` 会进入注册页，创建管理员账号后登录使用。

> **Windows 上直接运行 slave_windows 的注意事项**：`slave_windows/win/*.go` 全部是
> `import "C"` 的 cgo 文件（调用 Windows API）。如果本机没有可用的 C 编译器 / 未启用 CGO，
> 会报 `build constraints exclude all Go files in .../win` —— 这不是包路径问题，而是 cgo
> 约束把整个 `win` 包排除了。正确方式：
>
> ```powershell
> # 使用仓库自带的 MinGW-w64（或已安装的 MSYS2/TDM-GCC），启用 cgo
> $env:PATH = "$env:PATH;C:\msys64\mingw64\bin"
> $env:CGO_ENABLED = "1"
> go run .\main.go
> ```
>
> 更推荐先 `slave_windows\build.bat` 编译出 exe，再用 `dist\slave_windows\commander-slave-windows.exe` 运行。

> 如果你没有手动安装 gcc，可以按下面方式处理：
>
> 1. **只运行 slave_windows（不需要 gcc）**：执行 `slave_windows\run.bat`，它会优先直接运行
>    `dist\slave_windows\commander-slave-windows.exe`；运行阶段不依赖任何 C 编译器。
> 2. **需要重新编译，但 gcc 没有加入 PATH**：`slave_windows\build.bat` / `run.bat rebuild`
>    会自动探测 `C:\msys64\mingw64\bin`、`C:\msys64\ucrt64\bin`、`C:\TDM-GCC-64\bin`
>    等常见 MinGW 安装位置（本机已装 MSYS2 时无需手动配置 PATH）。
> 3. **机器上确实没有 C 编译器**：安装 MSYS2 后执行 `pacman -S mingw-w64-x86_64-gcc`，或在
>    其它有编译环境的机器上编译好，把 `dist\slave_windows\commander-slave-windows.exe` 和
>    同目录的 `configs.yaml` 一起复制到目标 Windows 机器直接运行。
>
> ⚠️ `go env -w CGO_ENABLED=1` 是全局设置；当 gcc 不在 PATH 时，所有 cgo 构建（包括 `go run`）
> 都会失败。不需要 cgo 时可用 `go env -w CGO_ENABLED=0` 恢复；编译 slave_windows 时直接使用
> `slave_windows\run.bat` / `build.bat` 即可，它们会自动补充编译器环境。

## 配置说明

### master（`master/configs.yaml`）

```yaml
httpServer:
  prod: "18888"        # Web/API 端口
udpServer:
  prod: 16666          # slave 通讯端口
tcpServer:
  prod: 17777          # 预留

exeStoreHousePath: "/data/exeStoreHouse"   # 可执行文件仓库
projectPath: "/data/projectPath"           # 项目文件目录

jwt:
  secret: "change-me"  # 生产必须修改
  expire: 86400

dbPath:
  data: "/data/master_db/data.db"          # boltdb 主库
  performance: "/data/master_db/performance.db"

security:
  passwordExpireDays: 30   # 密码过期天数
  loginFailLimit: 5        # 登录失败阈值
  lockMinutes: 30          # 锁定分钟数
  auditRetentionDays: 90   # 审计保留天数
  trustedProxies: []       # 可信反向代理 IP/CIDR（配合 Nginx 使用）
```

### slave（`slave_linux/configs.yaml` / `slave_windows/configs.yaml`）

```yaml
master:
  host: 10.0.40.203     # master 地址（按实际环境修改）
  port: 16666
masterHttp: "http://10.0.40.203:18888"   # master HTTP 地址

exeStoreHousePath: "/data/exeStoreHousePath_Linux/"
exeStoreHouseLogs: "/data/exeStoreHouseLogs/"
projectExeStoreHousePath: "/data/projectExeStoreHousePath_Linux/"
dbPath:
  data: "/data/slave_linux_db/data.db"
fileServer:
  port: "18889"
  secret: "change-me"
```

> Docker 部署默认配置见 [`deploy/docker/`](deploy/docker/)：master 地址统一为 `10.0.40.203`（如果 master 与 slave 在同一 compose 网络，也可以改回服务名 `master`），数据统一放 `/data` 数据卷。

## 安全机制

| 能力 | 说明 |
| --- | --- |
| 密码轮换 | 默认 30 天过期，过期后登录只能进改密页；修改后其它会话令牌失效 |
| IP 白名单 | 设置页维护，支持 IP/CIDR；为空不启用；启用后仅白名单 IP 可登录，并豁免登录锁定 |
| 暴力登录防护 | 同 IP 5 次失败锁定 30 分钟（持久化，重启不丢，到期自动解锁） |
| 操作/安全审计 | 登录成功/失败、锁定、改密、白名单变更、业务操作等；保留 90 天，支持删除与 CSV 导出 |
| 反向代理适配 | 仅当直连地址为本机/内网或在 `trustedProxies` 中时，才信任 `X-Real-IP`/`X-Forwarded-For` |

> 生产环境建议：使用 Nginx/Caddy 前置 HTTPS、限制 18888 端口来源、修改默认 `jwt.secret`、将 master 与 slave 放在同一内网/VPC。

## 目录结构

```
commander/
├── common/            # 公共模块：配置、协议、实体、工具、日志、Docker 客户端
├── master/            # 控制面：Web/HTTP/UDP、页面、DAO、安全审计、定时任务
├── slave_linux/       # Linux 节点：系统采集、Docker、文件服务、网关、网络转发
├── slave_windows/     # Windows 节点：主机信息采集（cgo）
├── deploy/docker/     # Docker 部署配置模板
├── scripts/           # Go 环境自检、干净安装 Go 等辅助脚本
├── doc/ img/          # 文档与截图
├── test_script/       # 协议/任务测试辅助程序
├── test_server/       # 测试服务
├── DEPLOY.md          # 部署与编译详细文档
├── 产品文档.md        # 历史版产品设计文档（部分内容可能滞后）
└── README.md
```

## 使用场景

- **个人开发者 / 独立开发者**：一台或几台云主机，统一管理 Docker 项目、部署脚本、主机监控，数据完全自持；
- **小团队 / 外包交付**：给客户内网部署一套轻量控制台，集中管理多台服务器与项目，不引入重体系；
- **家庭实验室 / 内网运维**：HomeLab、NAS、树莓派等内网设备统一 Docker 与进程管理（先保证内网可达）；
- **单机多 Docker 项目**：替代「一堆 docker run + systemd + 手写脚本 + Portainer」的组合；
- **轻量 CI/CD 场景**：以「可执行文件项目 / Docker 镜像项目」为核心，完成从构建产物到服务器部署的闭环；
- **教学 / 学习 Go 全栈**：master/slave、UDP/TCP 协议、WebSocket、Docker SDK、嵌入式数据库、Vue2 页面，代码量适中便于阅读改造。

**不适合**：大规模公有云集群、需要多租户/RBAC 的企业平台、强依赖 Kubernetes 的云原生场景、需要通过等保/国密审计的场景（见下节）。

## 不足之处与已知限制

> 这一节用于如实说明项目边界，避免在错误的场景里选型。

**架构与可用性**

- master 是单点，**暂无集群/高可用**；master 故障时需要人工恢复（规划后续使用 Raft 实现多 master）；
- 数据使用单个 boltdb 文件，**没有内置分片/热备份**，备份需要停机或自行复制数据文件（后续会补充备份/导出与更稳的写放大处理）；
- master 与 slave 通讯是自研 UDP/TCP 协议，**暂未做传输加密与双向强身份认证**，默认只适合内网/可信网络；公网部署需要额外组网隔离（后续规划非对称加密/签名）。

**安全**

- 目前是**单管理员账号**，没有多用户、RBAC、SSO/OIDC，也没有操作审批流；
- 密码仍以 **MD5** 形式存储（为兼容历史数据，后续计划迁移 bcrypt/argon2）；JWT 中携带密码摘要用于会话校验，改密即失效，但机制偏重；
- 管理面板默认 **HTTP 明文**，生产必须自行加 TLS（Nginx/Caddy 反代）；
- 登录锁定按 IP 维度，NAT/代理后多人共用 IP 时可能互相影响（白名单可缓解）。

**功能完整度**

- slave_windows 目前以主机信息采集为主，Docker/进程等多数能力仍是占位 TODO；
- slave_linux 依赖 cgo（x86 内联汇编），**仅支持 linux/amd64**；arm64 主机需要 Docker qemu 模拟构建；
- 项目网关是 L4（TCP）基础实现，轮询/健康检查/黑白名单/限流等能力正在完善，并非完整 LVS；
- 网络转发已支持 HTTP(S)/SOCKS5/TCP，UDP 转发仍在完善；
- 「一键安装 Docker + 用容器部署 Commander」与网关优化属于下一阶段工作；
- 监控指标为轻量采集，非 Prometheus 级别的时间序列，超长时间/超大规模数据会做降采样清理。

**工程质量**

- 自动化测试与 CI 仍不足（当前以脚本化端到端冒烟为主，后续补齐 `go test`）；
- 前端是 Bootstrap3 + Vue2 的本地静态资源方案（无需 Node 构建、离线可用，但技术栈偏老，移动端适配较基础，不支持 IE）；
- 文档与界面以中文为主，暂未做国际化；API 未提供 OpenAPI 规范，接口仍可能随版本调整；
- 没有内置 systemd/nssm 等服务托管，进程守护需自行配置；
- 版本仍为 0.x，**数据库结构与接口存在变更可能**，升级前请备份数据。

## 路线图

### 已完成 / 第一阶段

- [x] UI 整理：本地化前端依赖、统一 CSS/JS、去掉外部链接、修复 WebSocket 地址硬编码
- [x] 登录安全：密码 30 天轮换强制改密、IP 白名单、5 次失败锁定 30 分钟、操作与安全审计（90 天保留/导出）
- [x] 内置 `/docs` 使用文档页、`DEPLOY.md` 部署文档、三个组件 Dockerfile 与 compose、sh/bat 编译脚本
- [x] 嵌入式数据库连接复用与并发稳定性修复，修复环境部署页空指针等历史问题

### 第二阶段（下一步）

- [ ] 项目网关（L4）：LVSModel（random/poll）、健康检查、连接池、优雅关闭、黑白名单/IP 限流
- [ ] 网络转发：完善 HTTP(S)/SOCKS5/TCP，新增 UDP 转发，动态规则与持久化
- [ ] 嵌入式数据库：备份/导出、并发与锁优化、补充 `go test`

### 第三阶段

- [ ] 「环境部署」一键安装 Docker（含 Compose）并用容器方式部署 Commander
- [ ] 更完善的 Docker 项目 CICD 流程（git 拉取 → 构建 → 部署）
- [ ] master 多节点（Raft）、通讯加密与签名
- [ ] 多用户/RBAC、密码哈希升级、TLS 一体化
- [ ] 内置 Docker 镜像仓库、工作流/流水线编排、MCP 接口

> 详细阶段拆分见 [todo.txt](todo.txt)。

## 贡献指南

欢迎 Issue / PR：

1. Fork 仓库并从 `master` 或最新分支开发；
2. 编译前先运行 `./build.sh`（会自动做 Go 环境自检）；提交前确保 `master`、`common` 可编译；
3. 保持提交范围聚焦，一个 PR 解决一个问题，附上复现步骤/日志；
4. 涉及安全相关改动（认证、权限、命令执行、容器操作）请在 PR 说明中注明影响面；
5. 不引入 Node.js 构建链或外部数据库，保持「单二进制 + 嵌入式存储 + 本地静态资源」的部署体验。

反馈问题时请附：Commander 版本/commit、master 与 slave 操作系统、部署方式（二进制/Docker）、相关日志（master `stdout/stderr` 与 slave 日志）。

## License

[MIT](LICENSE) © ManGe

---

如果这个项目对你有帮助，欢迎 Star ⭐ 支持一下。
