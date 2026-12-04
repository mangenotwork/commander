#!/usr/bin/env bash
# ==========================================================
# 一键修复 Go 安装目录损坏（Linux）
#
# 典型报错：
#   # runtime/internal/sys
#   /usr/local/go/src/runtime/internal/sys/intrinsics_common.go:9:5:
#       len8tab redeclared in this block
#       /usr/local/go/src/runtime/internal/sys/intrinsics.go:76:7:
#       other declaration of len8tab
#
# 根因：用新版本 Go 覆盖解压到旧安装目录，旧版本源码文件没有清理，
#       新旧两套 intrinsics 文件同时参与编译（golang/go#60983）。
#       这不是项目代码问题，重装一次干净的 Go 即可。
#
# 用法：
#   sudo bash scripts/fix_go_env.sh
#   sudo GO_VERSION=1.25.0 bash scripts/fix_go_env.sh
#   sudo GO_MIRROR=https://golang.google.cn/dl bash scripts/fix_go_env.sh
#
# 脚本行为：
#   1. 先运行 scripts/check_go_env.sh 自检；
#   2. 自检通过：直接退出，不做任何修改；
#   3. 自检发现“标准库重复声明/旧文件残留”：
#      调用 scripts/install_go.sh 备份旧 GOROOT 并安装干净的 Go；
#      再次用新 Go 编译标准库验证；
#   4. 检查 slave_linux 需要的 gcc 是否安装，给出提示。
# ==========================================================
set -uo pipefail

ROOT_DIR=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
GO_VERSION=${GO_VERSION:-1.25.0}
GO_MIRROR=${GO_MIRROR:-https://go.dev/dl}

info() { printf '[fix-go-env] %s\n' "$*"; }
die()  { printf '[fix-go-env][ERROR] %s\n' "$*" >&2; exit 1; }

[ "$(uname -s)" = "Linux" ] || die "本脚本用于 Linux；Windows/macOS 请使用项目 Docker 构建或在对应平台重装 Go"

command -v go >/dev/null 2>&1 || die "未找到 go 命令，请先安装 Go（或直接运行 scripts/install_go.sh）"

# 1. 先做自检
info "运行 Go 环境自检 ..."
CHECK_OUT=$(bash "$ROOT_DIR/scripts/check_go_env.sh" 2>&1)
CHECK_RC=$?
printf '%s\n' "$CHECK_OUT"
if [ "$CHECK_RC" -eq 0 ]; then
    info "Go 环境正常，无需修复。"
    exit 0
fi

# 2. 只处理典型的“安装目录残留”问题，其它异常交给用户判断
if ! printf '%s' "$CHECK_OUT" | grep -Eq 'redeclared|残留旧版本|intrinsics_common|标准库编译失败'; then
    die "Go 环境异常，但不是典型的“安装目录残留”问题；请根据上方自检输出处理"
fi

info "检测到 Go 安装目录损坏（旧版本文件残留），开始干净重装 Go ${GO_VERSION} ..."
GOROOT_DIR=$(go env GOROOT 2>/dev/null || true)
if [ -z "$GOROOT_DIR" ]; then
    GOROOT_DIR=/usr/local/go
fi
info "当前 GOROOT：$GOROOT_DIR（旧目录会先备份为 ${GOROOT_DIR}.bak.<时间戳>）"

GOROOT_DIR="$GOROOT_DIR" GO_VERSION="$GO_VERSION" GO_MIRROR="$GO_MIRROR" \
    bash "$ROOT_DIR/scripts/install_go.sh" \
    || die "Go 重装失败，请看上方 install-go 输出"

NEW_GO="$GOROOT_DIR/bin/go"
[ -x "$NEW_GO" ] || die "未找到新安装的 go：$NEW_GO"

# 3. 用新 Go 验证标准库（关键：确认 redeclared 错误消失）
info "刷新 PATH 并验证新 Go ..."
export PATH="$GOROOT_DIR/bin:$PATH"
hash -r 2>/dev/null || true
info "新 Go 版本：$("$NEW_GO" version)"
info "编译标准库自检（CGO_ENABLED=0）..."
if ! CGO_ENABLED=0 "$NEW_GO" build std; then
    die "重装后标准库仍无法编译，请检查 $GOROOT_DIR 是否还有残留文件：ls -l $GOROOT_DIR/src/runtime/internal/sys/"
fi

# 4. slave_linux 使用 cgo，检查 gcc
CC_BIN=${CC:-gcc}
if ! command -v "$CC_BIN" >/dev/null 2>&1; then
    info "注意：slave_linux 的 linux/CPU_id.go 使用 cgo，还需要安装 gcc。"
    if command -v yum >/dev/null 2>&1; then
        info "  RHEL/CentOS: yum install -y gcc glibc-devel"
    fi
    if command -v apt-get >/dev/null 2>&1; then
        info "  Debian/Ubuntu: apt-get install -y gcc libc6-dev"
    fi
else
    info "C 编译器检查通过：$CC_BIN"
fi

info "修复完成。如果 PATH 中仍有旧 Go 路径，请确认 go 指向 $GOROOT_DIR/bin："
which -a go 2>/dev/null || true
go version || true
GO_CMD=$(command -v go 2>/dev/null || true)
if [ -n "$GO_CMD" ] && [ "$GO_CMD" != "$GOROOT_DIR/bin/go" ]; then
    info "警告：当前 shell 中的 go 仍来自 $GO_CMD"
    info "      请执行：export PATH=\"$GOROOT_DIR/bin:\$PATH\" && hash -r"
fi
info "接下来可直接运行：cd slave_linux && ./run.sh"
