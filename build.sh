#!/usr/bin/env bash
# ==========================================================
# 一键编译 / 构建 Docker 镜像（Linux / macOS / Git Bash）
#
# 用法：
#   ./build.sh                         # 依次编译 master、slave_linux、slave_windows 二进制
#   ./build.sh docker                  # 构建 master、slave_linux 镜像（Windows 容器模式下再加 slave_windows）
#   ./build.sh master                  # 只编译 master 二进制
#   ./build.sh slave_linux docker      # 只构建 slave_linux 镜像
#   ./build.sh slave_windows binary    # 只编译 slave_windows exe
#   ./build.sh clean                   # 清理 dist 目录
#
# 各组件的详细参数见 master/build.sh、slave_linux/build.sh、slave_windows/build.sh。
# ==========================================================
set -uo pipefail

ROOT_DIR=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)

info() { printf '[build] %s\n' "$*"; }
die()  { printf '[build][ERROR] %s\n' "$*" >&2; exit 1; }

usage() {
    cat <<'EOF'
用法：./build.sh [all|docker|master|slave_linux|slave_windows|clean|help] [binary|docker|clean]

  all    （默认）依次编译 master、slave_linux、slave_windows 二进制
  docker          构建 Docker 镜像：
                    - master / slave_linux 在任意平台的 Docker 上构建；
                    - slave_windows 只能在 Windows 容器模式（或 Windows 宿主机）上构建，
                      其他 Docker 引擎会跳过并提示。
  master|slave_linux|slave_windows
                  只构建指定组件，第二个参数可指定 binary / docker / clean，
                  不指定时默认 binary（slave_linux 的 build.bat 默认 docker）。
  clean           清理 dist 目录
  help            显示本帮助
EOF
}

run_component() {
    local name=$1
    local action=${2:-}
    if [ -n "$action" ]; then
        "$ROOT_DIR/$name/build.sh" "$action"
    else
        "$ROOT_DIR/$name/build.sh"
    fi
}

build_binaries() {
    local failed=()
    for name in master slave_linux slave_windows; do
        info "===== 编译 $name ====="
        if ! run_component "$name" binary; then
            failed+=("$name")
        fi
    done
    if [ ${#failed[@]} -gt 0 ]; then
        die "以下组件编译失败：${failed[*]}（可单独执行对应目录的 build.sh 查看详细原因）"
    fi
    info "所有二进制编译完成，产物位于 $ROOT_DIR/dist/"
}

build_docker_images() {
    command -v docker >/dev/null 2>&1 || die "未找到 docker 命令，请先安装 Docker"
    local docker_os
    docker_os=$(docker info --format '{{.OSType}}' 2>/dev/null || true)
    if [ -z "$docker_os" ]; then
        die "无法连接 Docker 或获取引擎类型（docker info 执行失败），请确认 Docker 已启动"
    fi
    info "当前 Docker 引擎类型：$docker_os"

    local failed=()
    case "$docker_os" in
        windows)
            info "Windows 容器模式：只能构建 slave_windows 镜像（master / slave_linux 是 Linux 镜像）"
            if ! run_component slave_windows docker; then
                failed+=("slave_windows")
            fi
            info "如需构建 master / slave_linux 镜像，请切换到 Docker Desktop 的 Linux containers 模式"
            ;;
        linux)
            for name in master slave_linux; do
                info "===== 构建 $name 镜像 ====="
                if ! run_component "$name" docker; then
                    failed+=("$name")
                fi
            done
            info "跳过 slave_windows 镜像：该镜像需要在 Windows 容器模式的 Docker（或 Windows 宿主机）上构建："
            info "  slave_windows\\build.bat docker      (Windows)"
            info "  ./slave_windows/build.sh docker      (Windows 容器模式下的 Git Bash)"
            ;;
        *)
            die "未知的 Docker 引擎类型：$docker_os"
            ;;
    esac

    if [ ${#failed[@]} -gt 0 ]; then
        die "以下镜像构建失败：${failed[*]}"
    fi
}

clean_all() {
    rm -rf "$ROOT_DIR/dist"
    info "已清理：$ROOT_DIR/dist"
}

case "${1:-all}" in
    all) build_binaries ;;
    docker) build_docker_images ;;
    master|slave_linux|slave_windows)
        run_component "$1" "${2:-}"
        ;;
    clean) clean_all ;;
    help|-h|--help) usage ;;
    *) usage; die "未知参数：$1" ;;
esac
