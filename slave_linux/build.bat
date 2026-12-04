@echo off
chcp 65001 >nul
setlocal enabledelayedexpansion

rem ==========================================================
rem slave_linux 编译 / Docker 镜像构建脚本（Windows）
rem
rem slave_linux 依赖 cgo（linux/CPU_id.go），Windows 上无法直接编译 Linux 版本，
rem 因此默认目标是通过 Docker Desktop（Linux 容器模式）构建镜像。
rem 如需在 Windows 上交叉编译（需要自己准备 Linux 交叉 C 编译器），
rem 设置 CC 后执行：build.bat binary
rem
rem 用法：
rem   build.bat            构建 Docker 镜像，默认目标（需要 Docker Desktop Linux 模式）
rem   build.bat docker     同上
rem   build.bat binary     交叉编译（需要 CC 指向 Linux 交叉编译器，通常不推荐）
rem   build.bat clean      清理编译产物
rem
rem 可用环境变量：GOOS GOARCH CC OUT_DIR TAG IMAGE GO_IMAGE GOPROXY SKIP_GO_ENV_CHECK
rem ==========================================================

cd /d "%~dp0"
set "SCRIPT_DIR=%CD%"
for %%I in ("%SCRIPT_DIR%\..") do set "ROOT_DIR=%%~fI"

set "TARGET=%~1"
if "%TARGET%"=="" set "TARGET=docker"

if not defined GOOS set "GOOS=linux"
if not defined GOARCH set "GOARCH=amd64"
if not defined CGO_ENABLED set "CGO_ENABLED=1"
if not defined TAG set "TAG=latest"
if not defined IMAGE set "IMAGE=commander/slave_linux:%TAG%"
if not defined GO_IMAGE set "GO_IMAGE=golang:1.25-bookworm"
if not defined GOPROXY set "GOPROXY=https://goproxy.cn,direct"
if not defined OUT_DIR set "OUT_DIR=%ROOT_DIR%\dist\slave_linux"

if /I "%TARGET%"=="docker" goto :build_docker
if /I "%TARGET%"=="binary" goto :build_binary
if /I "%TARGET%"=="bin" goto :build_binary
if /I "%TARGET%"=="clean" goto :clean
if /I "%TARGET%"=="help" goto :usage
if /I "%TARGET%"=="-h" goto :usage
if /I "%TARGET%"=="--help" goto :usage
echo [slave_linux][ERROR] 未知参数：%TARGET%
goto :usage_error

:check_go
where go >nul 2>nul
if errorlevel 1 (
    echo [slave_linux][ERROR] 未找到 go 命令，请安装 Go 1.21+ 并加入 PATH
    exit /b 1
)
if /I "%SKIP_GO_ENV_CHECK%"=="1" exit /b 0
call "%ROOT_DIR%\scripts\check_go_env.bat"
if errorlevel 1 (
    echo [slave_linux][ERROR] Go 环境自检失败，请按上方提示修复，或设置 SKIP_GO_ENV_CHECK=1 跳过
    exit /b 1
)
exit /b 0

:build_docker
where docker >nul 2>nul
if errorlevel 1 (
    echo [slave_linux][ERROR] 未找到 docker 命令，请安装 Docker Desktop
    exit /b 1
)
for /f "delims=" %%i in ('docker info --format "{{.OSType}}" 2^>nul') do set "DOCKER_OSTYPE=%%i"
if /I not "!DOCKER_OSTYPE!"=="linux" (
    echo [slave_linux][ERROR] 当前 Docker 引擎类型是 !DOCKER_OSTYPE!，构建 slave_linux 镜像需要 Linux 容器模式
    echo [slave_linux] 请在 Docker Desktop 中切换到 Linux containers 后重试
    exit /b 1
)
echo [slave_linux] 构建 Docker 镜像：%IMAGE%，Go 基础镜像 %GO_IMAGE%
docker build --build-arg "GO_IMAGE=%GO_IMAGE%" --build-arg "GOPROXY=%GOPROXY%" -f "%SCRIPT_DIR%\Dockerfile" -t "%IMAGE%" "%ROOT_DIR%"
if errorlevel 1 (
    echo [slave_linux][ERROR] Docker 镜像构建失败
    exit /b 1
)
echo [slave_linux] 完成：%IMAGE%
exit /b 0

:build_binary
call :check_go
if errorlevel 1 exit /b 1
if not defined CC (
    echo [slave_linux][ERROR] Windows 上编译 slave_linux 需要 Linux 交叉 C 编译器。
    echo [slave_linux] 请设置 CC 指向 Linux 交叉 gcc，例如：
    echo     set CC=x86_64-linux-gnu-gcc
    echo [slave_linux] 更推荐使用 Docker 构建：slave_linux\build.bat docker
    exit /b 1
)
where "%CC%" >nul 2>nul
if errorlevel 1 (
    echo [slave_linux][ERROR] 找不到 C 编译器：%CC%
    exit /b 1
)
if not exist "%OUT_DIR%" mkdir "%OUT_DIR%"
echo [slave_linux] 交叉编译：GOOS=%GOOS% GOARCH=%GOARCH% CGO_ENABLED=%CGO_ENABLED% CC=%CC%
pushd "%SCRIPT_DIR%"
set "GOOS=%GOOS%"
set "GOARCH=%GOARCH%"
set "CGO_ENABLED=%CGO_ENABLED%"
set "CC=%CC%"
go build -trimpath -buildvcs=false -ldflags="-s -w" -o "%OUT_DIR%\commander-slave-linux" .
set "RC=!ERRORLEVEL!"
popd
if not "!RC!"=="0" (
    echo [slave_linux][ERROR] 编译失败
    exit /b !RC!
)
copy /Y "%SCRIPT_DIR%\configs.yaml" "%OUT_DIR%\configs.yaml" >nul
echo [slave_linux] 完成：%OUT_DIR%\commander-slave-linux
exit /b 0

:clean
if exist "%OUT_DIR%" rmdir /s /q "%OUT_DIR%"
echo [slave_linux] 已清理：%OUT_DIR%
exit /b 0

:usage
echo 用法：build.bat [docker^|binary^|clean^|help]
echo.
echo   docker  （默认）构建 Docker 镜像，需要 Docker Desktop 处于 Linux 容器模式
echo   binary          交叉编译二进制，需要设置 CC 指向 Linux 交叉 C 编译器
echo   clean           清理编译产物
echo.
echo 环境变量：GOOS GOARCH CC OUT_DIR TAG IMAGE GO_IMAGE GOPROXY SKIP_GO_ENV_CHECK
exit /b 0

:usage_error
exit /b 1
