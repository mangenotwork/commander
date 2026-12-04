#!/usr/bin/env bash
# ==========================================================
# master 编译 / Docker 镜像构建脚本（Linux / macOS / Git Bash）
#
# 用法：
#   ./build.sh            # 编译 master 二进制（默认 linux/amd64，纯 Go 无 cgo）
#   ./build.sh binary     # 同上
#   ./build.sh docker     # 构建 Docker 镜像（需要 docker）
#   ./build.sh clean      # 清理编译产物
#   ./build.sh help       # 查看帮助
#
# 可用环境变量：
#   GOOS GOARCH CGO_ENABLED  默认 linux amd64 0（master 不依赖 cgo）
#   OUT_DIR                  产物目录，默认 ../dist/master
#   TAG / IMAGE              Docker 镜像 tag / 完整镜像名，默认 latest / commander/master:latest
#   GO_IMAGE                 Docker 构建用的 Go 基础镜像，默认 golang:1.25-bookworm
#   GOPROXY                  模块代理，默认 https://goproxy.cn,direct
#   SKIP_GO_ENV_CHECK=1      跳过 Go 环境自检
# ==========================================================
set -euo pipefail

SCRIPT_DIR=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
ROOT_DIR=$(cd "$SCRIPT_DIR/.." && pwd)

TARGET=${1:-binary}
GOOS=${GOOS:-linux}
GOARCH=${GOARCH:-amd64}
CGO_ENABLED=${CGO_ENABLED:-0}
OUT_DIR=${OUT_DIR:-"$ROOT_DIR/dist/master"}
TAG=${TAG:-latest}
IMAGE=${IMAGE:-"commander/master:$TAG"}
GO_IMAGE=${GO_IMAGE:-golang:1.25-bookworm}
GOPROXY=${GOPROXY:-https://goproxy.cn,direct}
SKIP_GO_ENV_CHECK=${SKIP_GO_ENV_CHECK:-0}

info() { printf '[master] %s\n' "$*"; }
die()  { printf '[master][ERROR] %s\n' "$*" >&2; exit 1; }

# Git Bash/MSYS 下调用 Windows 版 go/docker 时，把 POSIX 路径转成 Windows 路径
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

  binary  （默认）编译 master 二进制（默认 linux/amd64）
  docker          构建 Docker 镜像
  clean           清理编译产物
  help            显示本帮助

环境变量：
  GOOS=linux GOARCH=amd64 CGO_ENABLED=0
  OUT_DIR=../dist/master
  TAG=latest IMAGE=commander/master:latest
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

build_binary() {
    check_go
    local bin_ext=""
    [ "$GOOS" = "windows" ] && bin_ext=".exe"
    mkdir -p "$OUT_DIR"
    info "编译 master：GOOS=$GOOS GOARCH=$GOARCH CGO_ENABLED=$CGO_ENABLED"
    local out
    out=$(native_path "$OUT_DIR/commander-master$bin_ext")
    (
        cd "$SCRIPT_DIR"
        GOOS="$GOOS" GOARCH="$GOARCH" CGO_ENABLED="$CGO_ENABLED" \
            go build -trimpath -buildvcs=false -ldflags="-s -w" -o "$out" .
    )
    cp "$SCRIPT_DIR/configs.yaml" "$OUT_DIR/configs.yaml"
    rm -rf "$OUT_DIR/views" "$OUT_DIR/static"
    cp -r "$SCRIPT_DIR/views" "$OUT_DIR/views"
    cp -r "$SCRIPT_DIR/static" "$OUT_DIR/static"
    info "完成：$OUT_DIR/commander-master$bin_ext"
}

build_docker() {
    command -v docker >/dev/null 2>&1 || die "未找到 docker 命令，请先安装 Docker"
    local ctx dockerfile
    ctx=$(native_path "$ROOT_DIR")
    dockerfile=$(native_path "$SCRIPT_DIR/Dockerfile")
    info "构建 Docker 镜像：$IMAGE（Go 基础镜像 $GO_IMAGE）"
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
