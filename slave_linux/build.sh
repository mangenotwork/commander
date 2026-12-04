#!/usr/bin/env bash
# ==========================================================
# slave_linux 编译 / Docker 镜像构建脚本（Linux）
#
# 注意：slave_linux 的 linux/CPU_id.go 使用 cgo（内联汇编读取 CPUID），
# 必须用 CGO_ENABLED=1 + gcc 编译；Windows/macOS 上建议直接使用
# ./build.sh docker 在容器里编译。
#
# 用法：
#   ./build.sh            # 编译 slave_linux 二进制（linux/amd64，cgo）
#   ./build.sh binary     # 同上
#   ./build.sh docker     # 构建 Docker 镜像（推荐，镜像内自带 gcc）
#   ./build.sh clean      # 清理编译产物
#   ./build.sh help       # 查看帮助
#
# 可用环境变量：
#   GOOS=linux GOARCH=amd64 CGO_ENABLED=1 CC=gcc
#   OUT_DIR        产物目录，默认 ../dist/slave_linux
#   TAG / IMAGE    Docker 镜像 tag / 完整镜像名
#   GO_IMAGE       Docker 构建用的 Go 基础镜像，默认 golang:1.25-bookworm
#   GOPROXY        模块代理
#   SKIP_GO_ENV_CHECK=1  跳过 Go 环境自检
# ==========================================================
set -euo pipefail

SCRIPT_DIR=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
ROOT_DIR=$(cd "$SCRIPT_DIR/.." && pwd)

TARGET=${1:-binary}
GOOS=${GOOS:-linux}
GOARCH=${GOARCH:-amd64}
CGO_ENABLED=${CGO_ENABLED:-1}
CC=${CC:-gcc}
OUT_DIR=${OUT_DIR:-"$ROOT_DIR/dist/slave_linux"}
TAG=${TAG:-latest}
IMAGE=${IMAGE:-"commander/slave_linux:$TAG"}
GO_IMAGE=${GO_IMAGE:-golang:1.25-bookworm}
GOPROXY=${GOPROXY:-https://goproxy.cn,direct}
SKIP_GO_ENV_CHECK=${SKIP_GO_ENV_CHECK:-0}

info() { printf '[slave_linux] %s\n' "$*"; }
die()  { printf '[slave_linux][ERROR] %s\n' "$*" >&2; exit 1; }

native_path() {
    if command -v cygpath >/dev/null 2>&1; then
        cygpath -w "$1"
    else
        printf '%s' "$1"
    fi
}

usage() {
    cat <<'EOF'
用法：./build.sh [binary|docker|clean|help]

  binary  （默认）编译 slave_linux 二进制（linux/amd64 + cgo，需要 gcc）
  docker          构建 Docker 镜像（镜像内自带 gcc，推荐）
  clean           清理编译产物
  help            显示本帮助

环境变量：
  GOOS=linux GOARCH=amd64 CGO_ENABLED=1 CC=gcc
  OUT_DIR=../dist/slave_linux
  TAG=latest IMAGE=commander/slave_linux:latest
  GO_IMAGE=golang:1.25-bookworm GOPROXY=https://goproxy.cn,direct
  SKIP_GO_ENV_CHECK=1   跳过 Go 环境自检
EOF
}

check_go() {
    command -v go >/dev/null 2>&1 || die "未找到 go 命令，请安装 Go 1.21+ 并加入 PATH"
    if [ "$SKIP_GO_ENV_CHECK" != "1" ]; then
        "$ROOT_DIR/scripts/check_go_env.sh" \
            || die "Go 环境自检失败，请按上方提示修复（或设置 SKIP_GO_ENV_CHECK=1 跳过）"
    fi
}

check_cgo() {
    [ "$GOOS" = "linux" ] || die "slave_linux 仅支持 linux（当前 GOOS=$GOOS）"
    [ "$GOARCH" = "amd64" ] || die "linux/CPU_id.go 使用 x86 内联汇编，slave_linux 仅支持 linux/amd64（当前 GOARCH=$GOARCH）。在 arm64 主机上请使用 Docker 构建（镜像固定 linux/amd64，需要 qemu 模拟）：./build.sh docker"
    [ "$CGO_ENABLED" = "1" ] || die "slave_linux 需要 CGO_ENABLED=1（linux/CPU_id.go 使用 cgo）"
    command -v "$CC" >/dev/null 2>&1 \
        || die "找不到 C 编译器：$CC。cgo 编译需要 gcc：sudo apt-get install -y gcc libc6-dev"
    if [ "$(uname -s)" != "Linux" ] && [ "$CC" = "gcc" ]; then
        die "当前系统是 $(uname -s) 而不是 Linux，用默认 gcc 无法交叉编译 cgo 程序。
请改用 Docker 构建：./build.sh docker
或显式设置交叉编译器，例如：CC=x86_64-linux-gnu-gcc ./build.sh binary"
    fi
    if [ "$CC" = "gcc" ]; then
        case "$(uname -m)" in
            x86_64|amd64) ;;
            *) die "当前主机架构是 $(uname -m)，本机 gcc 无法生成 linux/amd64 cgo 程序（CPU_id.go 为 x86 内联汇编）。
请改用 Docker 构建（镜像固定 linux/amd64，需要 qemu 模拟）：./build.sh docker" ;;
        esac
    fi
}

build_binary() {
    check_go
    check_cgo
    mkdir -p "$OUT_DIR"
    info "编译 slave_linux：GOOS=$GOOS GOARCH=$GOARCH CGO_ENABLED=$CGO_ENABLED CC=$CC"
    local out
    out=$(native_path "$OUT_DIR/commander-slave-linux")
    (
        cd "$SCRIPT_DIR"
        GOOS="$GOOS" GOARCH="$GOARCH" CGO_ENABLED="$CGO_ENABLED" CC="$CC" \
            go build -trimpath -buildvcs=false -ldflags="-s -w" -o "$out" .
    )
    cp "$SCRIPT_DIR/configs.yaml" "$OUT_DIR/configs.yaml"
    info "完成：$OUT_DIR/commander-slave-linux"
}

build_docker() {
    command -v docker >/dev/null 2>&1 || die "未找到 docker 命令，请先安装 Docker"
    local ctx dockerfile
    ctx=$(native_path "$ROOT_DIR")
    dockerfile=$(native_path "$SCRIPT_DIR/Dockerfile")
    info "构建 Docker 镜像：$IMAGE（Go 基础镜像 $GO_IMAGE，cgo 编译）"
    docker build \
        --build-arg "GO_IMAGE=$GO_IMAGE" \
        --build-arg "GOPROXY=$GOPROXY" \
        -f "$dockerfile" \
        -t "$IMAGE" \
        "$ctx"
    info "完成：$IMAGE"
}

clean() {
    rm -rf "$OUT_DIR"
    info "已清理：$OUT_DIR"
}

case "$TARGET" in
    binary|bin) build_binary ;;
    docker)     build_docker ;;
    clean)      clean ;;
    help|-h|--help) usage ;;
    *) usage; die "未知参数：$TARGET" ;;
esac
