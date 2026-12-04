# escape=`
# ==========================================================
# slave_windows 镜像（Windows 容器，需要 Windows 版 Docker 引擎）
#
# 注意：slave_windows 已改为纯 Go 实现（无 cgo/gcc），可在任意平台交叉编译。
# 镜像本身仍是 Windows 容器（要运行 Windows 程序），因此本 Dockerfile 直接打包 exe：
#   1) 先执行 slave_windows\build.bat          -> 生成 dist\slave_windows\commander-slave-windows.exe
#   2) 再执行 slave_windows\build.bat docker   -> 生成镜像 commander/slave_windows:latest
# 或手工执行（在仓库根目录）：
#   docker build -f slave_windows/Dockerfile -t commander/slave_windows:latest .
#
# 说明：# escape=` 是 Windows Dockerfile 的写法，避免路径中的反斜杠被当作
# 转义/续行字符。
# ==========================================================
ARG WINDOWS_BASE=mcr.microsoft.com/windows/servercore:ltsc2022
FROM ${WINDOWS_BASE}

WORKDIR C:\app

# 由 slave_windows/build.bat（Windows 宿主机）预先编译好的可执行文件
COPY dist/slave_windows/commander-slave-windows.exe C:\app\commander-slave-windows.exe
# Docker 部署专用配置（可在 docker run 中挂载覆盖）
COPY deploy/docker/slave_windows/configs.yaml C:\app\configs.yaml

ENTRYPOINT ["C:\\app\\commander-slave-windows.exe"]
