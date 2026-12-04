#!/usr/bin/env bash
# ==========================================================
# 干净安装 Go 工具链（Linux）
#
# 用于修复 “GOROOT 中残留旧版本源码文件” 导致的编译错误，例如 slave_linux 的：
#   runtime/internal/sys ... len8tab redeclared in this block
# 原因是用新版本 Go 覆盖解压到旧目录，旧文件没有清理（golang/go#60983）。
#
# 脚本行为：
#   1. 下载官方 Go 压缩包；
#   2. 解压并校验包内 VERSION 与指定版本一致（提供 SHA256 时再做 sha256 校验）；
#   3. 把旧的 GOROOT 目录备份为 go.bak.<时间戳>（不会直接删除，便于回滚）；
#   4. 把新 Go 安装到 GOROOT 目录。
#
# 用法：
#   sudo bash scripts/install_go.sh
#   sudo GO_VERSION=1.25.0 bash scripts/install_go.sh
#   sudo GO_VERSION=1.25.0 SHA256=<官方 sha256> bash scripts/install_go.sh
#
# 可用环境变量：
#   GO_VERSION  要安装的版本，默认 1.25.0
#   GO_OS       默认 linux
#   GO_ARCH     默认 amd64
#   GO_MIRROR   下载镜像，默认 https://go.dev/dl
#   SHA256      可选，官方压缩包的 sha256，用于校验
#   GOROOT_DIR  安装目标目录，默认 /usr/local/go
# ==========================================================
set -euo pipefail

GO_VERSION=${GO_VERSION:-1.25.0}
GO_MIRROR=${GO_MIRROR:-https://go.dev/dl}
SHA256=${SHA256:-}
GOROOT_DIR=${GOROOT_DIR:-/usr/local/go}

info() { printf '[install-go] %s\n' "$*"; }
die()  { printf '[install-go][ERROR] %s\n' "$*" >&2; exit 1; }

case "${1:-}" in
    -h|--help)
        sed -n '2,27p' "$0" | sed 's/^# \{0,1\}//'
        exit 0
        ;;
    "") ;;
    *) die "未知参数：$1（可用 -h/--help 查看用法）" ;;
esac

# GO_OS / GO_ARCH 默认按当前主机推断
if [ -z "${GO_OS:-}" ]; then
    case "$(uname -s 2>/dev/null)" in
        Linux) GO_OS=linux ;;
        Darwin) GO_OS=darwin ;;
        *) GO_OS=linux ;;
    esac
fi
if [ -z "${GO_ARCH:-}" ]; then
    case "$(uname -m 2>/dev/null)" in
        x86_64|amd64) GO_ARCH=amd64 ;;
        aarch64|arm64) GO_ARCH=arm64 ;;
        armv7l) GO_ARCH=armv6l ;;
        *) GO_ARCH=amd64 ;;
    esac
fi

TARBALL="go${GO_VERSION}.${GO_OS}-${GO_ARCH}.tar.gz"
URL="${GO_MIRROR%/}/${TARBALL}"

TMP_DIR=$(mktemp -d)
BACKUP=""
INSTALLED=0
SUDO=""
cleanup() {
    rm -rf "$TMP_DIR"
    if [ "$INSTALLED" -ne 1 ] && [ -n "$BACKUP" ] && [ -e "$BACKUP" ] && [ ! -e "$GOROOT_DIR" ]; then
        printf '[install-go] 安装未完成，自动回滚旧 GOROOT：%s\n' "$BACKUP" >&2
        $SUDO mv "$BACKUP" "$GOROOT_DIR" 2>/dev/null || true
    fi
}
trap cleanup EXIT

command -v tar >/dev/null 2>&1 || die "未找到 tar 命令"

# root 权限（安装到 /usr/local/go 需要）
if [ "$(id -u)" -eq 0 ]; then
    SUDO=""
elif command -v sudo >/dev/null 2>&1; then
    SUDO="sudo"
else
    die "当前用户不是 root 且没有 sudo，请用 root 执行，或设置 GOROOT_DIR 到有写权限的目录"
fi

# 下载
info "下载 $URL"
if command -v curl >/dev/null 2>&1; then
    curl -fL --retry 2 -o "$TMP_DIR/$TARBALL" "$URL" || die "下载失败：$URL（可以设置 GO_MIRROR 使用国内镜像）"
elif command -v wget >/dev/null 2>&1; then
    wget -O "$TMP_DIR/$TARBALL" "$URL" || die "下载失败：$URL（可以设置 GO_MIRROR 使用国内镜像）"
else
    die "未找到 curl 或 wget，无法下载 Go 压缩包"
fi

# 校验
if [ -n "$SHA256" ]; then
    info "校验 sha256 ..."
    if command -v sha256sum >/dev/null 2>&1; then
        ACTUAL=$(sha256sum "$TMP_DIR/$TARBALL" | awk '{print $1}')
    elif command -v shasum >/dev/null 2>&1; then
        ACTUAL=$(shasum -a 256 "$TMP_DIR/$TARBALL" | awk '{print $1}')
    else
        die "未找到 sha256sum/shasum，无法校验；请去掉 SHA256 重新执行，或手工校验"
    fi
    [ "$ACTUAL" = "$SHA256" ] || die "sha256 校验失败：期望 $SHA256，实际 $ACTUAL"
else
    info "未提供 SHA256，跳过压缩包校验（仍会校验包内 VERSION）"
fi

info "解压并校验版本 ..."
tar -C "$TMP_DIR" -xzf "$TMP_DIR/$TARBALL"
[ -d "$TMP_DIR/go" ] || die "压缩包内容异常：未找到 go 目录"
VERFILE=$(head -n 1 "$TMP_DIR/go/VERSION" | tr -d '[:space:]')
[ "$VERFILE" = "go$GO_VERSION" ] || die "包内版本($VERFILE)与期望(go$GO_VERSION)不一致，请检查 GO_VERSION"
"$TMP_DIR/go/bin/go" version >/dev/null 2>&1 || die "解压出的 go 命令无法运行（架构不匹配？）"

# 备份旧安装并安装新版本
if [ -e "$GOROOT_DIR" ]; then
    # 防止用户把 GOROOT_DIR 误设成其他目录导致被移动/删除
    if [ ! -x "$GOROOT_DIR/bin/go" ] && [ ! -f "$GOROOT_DIR/VERSION" ]; then
        die "GOROOT_DIR 已存在但不是 Go 安装目录：$GOROOT_DIR（为避免误删，请检查 GOROOT_DIR 后重试）"
    fi
    BACKUP="${GOROOT_DIR}.bak.$(date +%Y%m%d%H%M%S)"
    info "备份旧安装：$GOROOT_DIR -> $BACKUP"
    $SUDO mv "$GOROOT_DIR" "$BACKUP"
fi
$SUDO mkdir -p "$(dirname "$GOROOT_DIR")"
$SUDO rm -rf "$GOROOT_DIR"
info "安装到 $GOROOT_DIR"
$SUDO mv "$TMP_DIR/go" "$GOROOT_DIR"
# 用 sudo 安装时把属主设为 root（与官方安装包行为一致）
if [ -n "$SUDO" ]; then
    $SUDO chown -R root:root "$GOROOT_DIR" 2>/dev/null || true
fi
INSTALLED=1

info "安装完成："
"$GOROOT_DIR/bin/go" version

cat <<EOF

[install-go] 后续操作：
  1) 确认 PATH 中先命中新版本：  go version
     如果仍是旧版本，请把 $GOROOT_DIR/bin 放到 PATH 最前面；
  2) 运行环境自检：  bash scripts/check_go_env.sh
  3) 重新编译 slave_linux：  bash slave_linux/build.sh
EOF
