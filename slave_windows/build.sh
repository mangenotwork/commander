#!/usr/bin/env bash
# ==========================================================
# slave_windows 编译 / Docker 镜像构建脚本（Linux / Git Bash）
#
# slave_windows 现已改为纯 Go 实现：
#   * 不再依赖 cgo，也不需要 gcc / MinGW-w64；
#   * 可在 Linux/macOS 上交叉编译出 Windows exe（CGO_ENABLED=0）；
#   * 主机信息采集使用 golang.org/x/sys/windows + registry。
#
# 用法：
#   ./build.sh            # 交叉编译 Windows exe（GOOS=windows CGO_ENABLED=0）
#   ./build.sh binary     # 同上
#   ./build.sh docker     # 构建 Windows 容器镜像（需要 Windows 容器模式的 Docker）
#   ./build.sh clean      # 清理编译产物
#   ./build.sh help       # 查看帮助
#
# 可用环境变量：
#   GOOS=windows GOARCH=amd64 CGO_ENABLED=0
#   OUT_DIR        产物目录，默认 ../dist/slave_windows
#   TAG / IMAGE    Docker 镜像 tag / 完整镜像名
#   WINDOWS_BASE   Docker 基础镜像，默认 mcr.microsoft.com/windows/servercore:ltsc2022
#   SKIP_GO_ENV_CHECK=1  跳过 Go 环境自检
# ==========================================================
set -euo pipefail

SCRIPT_DIR=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
ROOT_DIR=$(cd "$SCRIPT_DIR/.." && pwd)

TARGET=${1:-binary}
GOOS=${GOOS:-windows}
GOARCH=${GOARCH:-amd64}
CGO_ENABLED=${CGO_ENABLED:-0}
OUT_DIR=${OUT_DIR:-"$ROOT_DIR/dist/slave_windows"}
TAG=${TAG:-latest}
IMAGE=${IMAGE:-"commander/slave_windows:$TAG"}
WINDOWS_BASE=${WINDOWS_BASE:-mcr.microsoft.com/windows/servercore:ltsc2022}
SKIP_GO_ENV_CHECK=${SKIP_GO_ENV_CHECK:-0}

info() { printf '[slave_windows] %s\n' "$*"; }
die()  { printf '[slave_windows][ERROR] %s\n' "$*" >&2; exit 1; }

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

  binary  （默认）交叉编译 Windows exe（纯 Go，不需要 gcc）
  docker          构建 Windows 容器镜像（需要 Windows 容器模式 + 已编译好的 exe）
  clean           清理编译产物
  help            显示本帮助

环境变量：
  GOOS=windows GOARCH=amd64 CGO_ENABLED=0
  OUT_DIR=../dist/slave_windows
  TAG=latest IMAGE=commander/slave_windows:latest
  WINDOWS_BASE=mcr.microsoft.com/windows/servercore:ltsc2022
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
    [ "$GOOS" = "windows" ] || die "slave_windows 仅支持 windows（当前 GOOS=$GOOS）"
    [ "$CGO_ENABLED" = "0" ] || die "slave_windows 已改为纯 Go 实现，请使用 CGO_ENABLED=0"
    mkdir -p "$OUT_DIR"
    info "编译 slave_windows：GOOS=$GOOS GOARCH=$GOARCH CGO_ENABLED=$CGO_ENABLED（纯 Go，无需 gcc）"
    local out
    out=$(native_path "$OUT_DIR/commander-slave-windows.exe")
    (
        cd "$SCRIPT_DIR"
        GOOS="$GOOS" GOARCH="$GOARCH" CGO_ENABLED="$CGO_ENABLED" \
            go build -trimpath -buildvcs=false -ldflags="-s -w" -o "$out" .
    )
    cp "$SCRIPT_DIR/configs.yaml" "$OUT_DIR/configs.yaml"
    info "完成：$OUT_DIR/commander-slave-windows.exe"
}

build_docker() {
    command -v docker >/dev/null 2>&1 || die "未找到 docker 命令，请先安装 Docker"
    local os_type
    os_type=$(docker info --format '{{.OSType}}' 2>/dev/null || true)
    if [ "$os_type" != "windows" ]; then
        die "slave_windows 镜像只能在 Windows 容器模式的 Docker 上构建（当前引擎类型：${os_type:-未知}）。
请切换到 Docker Desktop 的 Windows containers 模式后重试，或直接在 Windows 上执行 slave_windows\\build.bat docker。"
    fi
    build_binary
    local ctx dockerfile
    ctx=$(native_path "$ROOT_DIR")
    dockerfile=$(native_path "$SCRIPT_DIR/Dockerfile")
    info "构建 Windows 容器镜像：$IMAGE（基础镜像 $WINDOWS_BASE）"
    docker build \
        --build-arg "WINDOWS_BASE=$WINDOWS_BASE" \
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
