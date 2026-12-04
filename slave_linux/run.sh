#!/usr/bin/env bash
# ==========================================================
# slave_linux 本地运行脚本（Linux）
#
# slave_linux 的 linux/CPU_id.go 使用 cgo（x86 内联汇编），因此运行前需要：
#   1. 一个干净的 Go 安装（不能是“覆盖升级”留下的混合目录）；
#   2. gcc 编译器；
#   3. linux/amd64 环境。
#
# 本脚本会先做环境自检，再以 CGO_ENABLED=1 运行 main.go，
# 避免直接 `go run main.go` 抛出难以理解的 stdlib 编译错误。
#
# 用法：
#   ./run.sh                  # 检查环境并 go run main.go
#   ./run.sh --flag ...       # 参数会透传给 main.go
# ==========================================================
set -euo pipefail

SCRIPT_DIR=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
ROOT_DIR=$(cd "$SCRIPT_DIR/.." && pwd)

info() { printf '[slave_linux] %s\n' "$*"; }
die()  { printf '[slave_linux][ERROR] %s\n' "$*" >&2; exit 1; }

[ "$(uname -s)" = "Linux" ] || die "slave_linux 只能在 Linux 上运行编译；当前系统：$(uname -s)"

# 1. Go 安装环境自检（可发现“覆盖升级”导致的 stdlib 重复声明问题）
info "检查 Go 环境 ..."
if ! bash "$ROOT_DIR/scripts/check_go_env.sh"; then
    die "Go 环境异常。可执行一键修复：sudo bash $ROOT_DIR/scripts/fix_go_env.sh"
fi

# 2. 架构与 cgo 编译器检查
ARCH=$(uname -m)
case "$ARCH" in
    x86_64|amd64)
        ;;
    *)
        die "linux/CPU_id.go 使用 x86 内联汇编，仅支持 linux/amd64；当前架构：$ARCH（可改用 Docker 构建：./build.sh docker）"
        ;;
esac

CC_BIN=${CC:-gcc}
if ! command -v "$CC_BIN" >/dev/null 2>&1; then
    echo "[slave_linux][ERROR] 找不到 C 编译器：$CC_BIN；slave_linux 的 linux/CPU_id.go 使用 cgo。"
    if command -v yum >/dev/null 2>&1; then
        echo "[slave_linux] RHEL/CentOS 安装：yum install -y gcc glibc-devel"
    fi
    if command -v apt-get >/dev/null 2>&1; then
        echo "[slave_linux] Debian/Ubuntu 安装：apt-get install -y gcc libc6-dev"
    fi
    exit 1
fi

# 3. 运行 slave_linux
info "启动 slave_linux：GOOS=linux GOARCH=amd64 CGO_ENABLED=1 CC=$CC_BIN go run main.go"
cd "$SCRIPT_DIR"
exec env GOOS=linux GOARCH=amd64 CGO_ENABLED=1 CC="$CC_BIN" go run main.go "$@"
