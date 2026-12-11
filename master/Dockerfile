# ==========================================================
# master 镜像（Linux 容器）
# 构建上下文必须是仓库根目录，例如：
#   docker build -f master/Dockerfile -t commander/master:latest .
# 也可直接执行：./master/build.sh docker
# ==========================================================
ARG GO_IMAGE=golang:1.25-bookworm
ARG GOPROXY=https://goproxy.cn,direct

# ---------- 编译阶段 ----------
FROM ${GO_IMAGE} AS builder
ARG GOPROXY
ENV CGO_ENABLED=0 \
    GO111MODULE=on \
    GOPROXY=${GOPROXY}

WORKDIR /src
COPY common/ ./common/
COPY master/ ./master/

WORKDIR /src/master
RUN go build -trimpath -buildvcs=false -ldflags="-s -w" -o /out/commander-master .

# ---------- 运行阶段 ----------
FROM debian:bookworm-slim

RUN apt-get update \
    && apt-get install -y --no-install-recommends ca-certificates tzdata \
    && rm -rf /var/lib/apt/lists/*

ENV TZ=Asia/Shanghai

WORKDIR /app
COPY --from=builder /out/commander-master /app/commander-master
# Web 页面与静态资源（master 以相对路径 ./views、./static 加载）
COPY master/views/ /app/views/
COPY master/static/ /app/static/
# Docker 部署专用配置（可在 docker run / compose 中挂载覆盖）
COPY deploy/docker/master/configs.yaml /app/configs.yaml

# 18888: Web / HTTP API    16666: UDP(slave 通讯)    17777: TCP
# 8300: Raft 集群节点间通讯（启用集群时需要）
EXPOSE 18888/tcp
EXPOSE 16666/udp
EXPOSE 17777/tcp
EXPOSE 8300/tcp

# 数据目录：db、可执行文件仓库、项目文件
VOLUME ["/data"]

ENTRYPOINT ["/app/commander-master"]
