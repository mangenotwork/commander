#!/usr/bin/env bash
# ==========================================================
# Go 构建环境自检
#
# 检测项：
#   1. go 命令是否存在、版本是否可用；
#   2. GOROOT/VERSION 与 go 命令版本是否一致（安装不完整）；
#   3. GOROOT 中是否残留旧版本 Go 源码文件。Go 1.21+ 的
#      runtime/internal/sys/intrinsics.go 已合并了 len8tab 等符号，
#      如果旧版 intrinsics_common.go 残留在同一目录，编译标准库时就会出现：
#        runtime/internal/sys ... len8tab redeclared in this block
#      这是覆盖升级 Go 未清理旧文件导致的（golang/go#60983），
#      也是 slave_linux 复现的编译错误根因。
#      注意：Go 1.25+ 已把该包迁移到 internal/runtime/sys，第 3 项专项文件
#      检测只对仍使用 runtime/internal/sys 的版本（约 1.21-1.24）生效，
#      其他版本由第 4 项 go build std 兜底；
#   4. 实际编译一次标准库（go build std）作为最终验证。
#
# 退出码：0 正常；1 环境异常（会打印修复方法）。
# 构建脚本可通过 SKIP_GO_ENV_CHECK=1 跳过本检查。
# ==========================================================
set -uo pipefail

CHECK_LOG="${TMPDIR:-/tmp}/commander-goenv-check.$$.log"
cleanup() { rm -f "$CHECK_LOG" 2>/dev/null || true; }
trap cleanup EXIT

info() { printf '[goenv] %s\n' "$*"; }
fail() { printf '\n[goenv][ERROR] %s\n' "$*" >&2; }

print_fix_hint() {
    cat >&2 <<'EOF'

修复方法（任选其一）：
  0) 一键修复（推荐）：
       sudo bash scripts/fix_go_env.sh
       # 或指定版本：
       sudo GO_VERSION=1.25.0 bash scripts/fix_go_env.sh
  1) 干净重装 Go（仓库已提供脚本，会自动备份旧的 GOROOT）：
       sudo bash scripts/install_go.sh
       # 或指定版本：
       sudo GO_VERSION=1.25.0 bash scripts/install_go.sh
  2) 手工重新安装：
       sudo rm -rf /usr/local/go
       curl -LO https://go.dev/dl/go1.25.0.linux-amd64.tar.gz
       sudo tar -C /usr/local -xzf go1.25.0.linux-amd64.tar.gz
  3) 使用项目 Docker 构建（镜像内固定使用干净、完整的 Go 版本）：
       bash master/build.sh docker
       bash slave_linux/build.sh docker

注意：在旧 Go 目录上直接覆盖解压（没有先删除旧目录）会留下两个版本的
源码文件，这正是 slave_linux 出现 runtime/internal/sys redeclared 错误的原因。
参考 https://github.com/golang/go/issues/60983
EOF
}

# 1. go 命令
if ! command -v go >/dev/null 2>&1; then
    fail "未找到 go 命令，请安装 Go 1.21+ 并加入 PATH。"
    print_fix_hint
    exit 1
fi

GOVER=$(go version 2>&1) || { fail "go version 执行失败：$GOVER"; exit 1; }
info "go 版本: $GOVER"

# 2. GOROOT
GOROOT=$(go env GOROOT 2>/dev/null) || { fail "go env GOROOT 执行失败"; exit 1; }
[ -n "$GOROOT" ] || { fail "go env GOROOT 输出为空"; exit 1; }
# Git Bash/MSYS 下把 Windows 路径转换成 POSIX 路径，便于后续文件判断
GOROOT_POSIX=$GOROOT
if command -v cygpath >/dev/null 2>&1; then
    GOROOT_POSIX=$(cygpath -u "$GOROOT")
fi
if [ ! -d "$GOROOT_POSIX" ]; then
    fail "GOROOT 不存在：$GOROOT"
    print_fix_hint
    exit 1
fi

GOVERSION=$(go env GOVERSION 2>/dev/null || true)
if [ -n "$GOVERSION" ] && [ -f "$GOROOT_POSIX/VERSION" ]; then
    VERFILE=$(head -n 1 "$GOROOT_POSIX/VERSION" | tr -d '[:space:]')
    if [ "$VERFILE" != "$GOVERSION" ]; then
        info "警告：go 命令版本($GOVERSION) 与 GOROOT/VERSION($VERFILE) 不一致，Go 安装可能不完整"
    fi
fi

# 3. 旧版本 stdlib 残留（slave_linux 编译错误的直接根因）
SYS_DIR="$GOROOT_POSIX/src/runtime/internal/sys"
if [ -f "$SYS_DIR/intrinsics_common.go" ] && grep -q 'len8tab' "$SYS_DIR/intrinsics.go" 2>/dev/null; then
    fail "检测到 GOROOT 中残留旧版本 Go 源码文件：
       $SYS_DIR/intrinsics_common.go
       新版 $SYS_DIR/intrinsics.go 中已经声明了 len8tab 等符号，
       两个文件同时参与编译就会报：
         runtime/internal/sys ... len8tab redeclared in this block
       你的 go 命令版本：$(go version | awk '{print $3}')
       这是 Go 安装目录被“覆盖升级”、旧文件未清理导致的问题（golang/go#60983）。"
    print_fix_hint
    exit 1
fi

# 4. 实际编译标准库（最可靠的验证）
info "编译标准库自检（go build std）..."
if ! CGO_ENABLED=0 go build std >"$CHECK_LOG" 2>&1; then
    cat "$CHECK_LOG" >&2
    fail "标准库编译失败，Go 安装环境异常。"
    print_fix_hint
    exit 1
fi

info "Go 环境自检通过（GOROOT=$GOROOT）"
exit 0
