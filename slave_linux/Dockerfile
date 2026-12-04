# ==========================================================
# slave_linux 镜像（Linux 容器）
# 注意：slave_linux 使用 cgo（linux/CPU_id.go，x86 内联汇编），必须在 Linux/amd64 下编译，
# 因此镜像固定为 linux/amd64（在 arm64 主机上构建需要 qemu 模拟，Docker Desktop 默认自带）。
# 镜像内已安装 gcc。
# 构建上下文必须是仓库根目录，例如：
#   docker build -f slave_linux/Dockerfile -t commander/slave_linux:latest .
# 也可直接执行：./slave_linux/build.sh docker
# ==========================================================
ARG GO_IMAGE=golang:1.25-bookworm
ARG GOPROXY=https://goproxy.cn,direct

# ---------- 编译阶段 ----------
FROM --platform=linux/amd64 ${GO_IMAGE} AS builder
ARG GOPROXY
ENV CGO_ENABLED=1 \
    GO111MODULE=on \
    GOPROXY=${GOPROXY}

RUN apt-get update \
    && apt-get install -y --no-install-recommends gcc libc6-dev \
    && rm -rf /var/lib/apt/lists/*

WORKDIR /src
COPY common/ ./common/
COPY slave_linux/ ./slave_linux/

WORKDIR /src/slave_linux
RUN go build -trimpath -buildvcs=false -ldflags="-s -w" -o /out/commander-slave-linux .

# ---------- 运行阶段 ----------
FROM --platform=linux/amd64 debian:bookworm-slim

# slave_linux 会在宿主机执行 bash 命令（ps/netstat/sysctl/nginx/docker 等），
# 这里尽量提供基础命令行工具；深度管理宿主机请参考 DEPLOY.md 的 host 模式说明。
RUN apt-get update \
    && apt-get install -y --no-install-recommends \
        ca-certificates tzdata bash procps net-tools iproute2 \
    && rm -rf /var/lib/apt/lists/*

ENV TZ=Asia/Shanghai

WORKDIR /app
COPY --from=builder /out/commander-slave-linux /app/commander-slave-linux
# Docker 部署专用配置（可在 docker run / compose 中挂载覆盖）
COPY deploy/docker/slave_linux/configs.yaml /app/configs.yaml

# 18889: 文件服务（master 上传/下载文件使用）
EXPOSE 18889/tcp

# 数据目录：嵌入式 db、可执行文件仓库、项目文件、日志
VOLUME ["/data"]

ENTRYPOINT ["/app/commander-slave-linux"]
