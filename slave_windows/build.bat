@echo off
chcp 65001 >nul
setlocal enabledelayedexpansion

rem ==========================================================
rem slave_windows 编译 / Docker 镜像构建脚本（Windows）
rem
rem slave_windows 已改为纯 Go 实现：
rem   * 不再依赖 cgo，也不需要 gcc / MinGW-w64；
rem   * 可直接 go build / go run，或在任意平台交叉编译 Windows exe。
rem
rem 用法：
rem   build.bat            编译 Windows exe（默认 windows/amd64，纯 Go）
rem   build.bat binary     同上
rem   build.bat docker     先编译 exe，再构建 Windows 容器镜像
rem   build.bat clean      清理编译产物
rem
rem 可用环境变量：GOOS GOARCH CGO_ENABLED OUT_DIR TAG IMAGE WINDOWS_BASE SKIP_GO_ENV_CHECK
rem ==========================================================

cd /d "%~dp0"
set "SCRIPT_DIR=%CD%"
for %%I in ("%SCRIPT_DIR%\..") do set "ROOT_DIR=%%~fI"

set "TARGET=%~1"
if "%TARGET%"=="" set "TARGET=binary"

if not defined GOOS set "GOOS=windows"
if not defined GOARCH set "GOARCH=amd64"
if not defined CGO_ENABLED set "CGO_ENABLED=0"
if not defined TAG set "TAG=latest"
if not defined IMAGE set "IMAGE=commander/slave_windows:%TAG%"
if not defined WINDOWS_BASE set "WINDOWS_BASE=mcr.microsoft.com/windows/servercore:ltsc2022"
if not defined OUT_DIR set "OUT_DIR=%ROOT_DIR%\dist\slave_windows"

if /I "%TARGET%"=="binary" goto :build_binary
if /I "%TARGET%"=="bin" goto :build_binary
if /I "%TARGET%"=="docker" goto :build_docker
if /I "%TARGET%"=="clean" goto :clean
if /I "%TARGET%"=="help" goto :usage
if /I "%TARGET%"=="-h" goto :usage
if /I "%TARGET%"=="--help" goto :usage
echo [slave_windows][ERROR] 未知参数：%TARGET%
goto :usage_error

:check_go
where go >nul 2>nul
if errorlevel 1 (
    echo [slave_windows][ERROR] 未找到 go 命令，请安装 Go 1.21+ 并加入 PATH
    exit /b 1
)
if /I "%SKIP_GO_ENV_CHECK%"=="1" exit /b 0
call "%ROOT_DIR%\scripts\check_go_env.bat"
if errorlevel 1 (
    echo [slave_windows][ERROR] Go 环境自检失败，请按上方提示修复，或设置 SKIP_GO_ENV_CHECK=1 跳过
    exit /b 1
)
exit /b 0

:build_binary
call :check_go
if errorlevel 1 exit /b 1
if /I not "%GOOS%"=="windows" (
    echo [slave_windows][ERROR] slave_windows 仅支持 windows，当前 GOOS=%GOOS%
    exit /b 1
)
if not "%CGO_ENABLED%"=="0" (
    echo [slave_windows][ERROR] slave_windows 已改为纯 Go 实现，请使用 CGO_ENABLED=0
    exit /b 1
)
if not exist "%OUT_DIR%" mkdir "%OUT_DIR%"
echo [slave_windows] 编译 slave_windows：GOOS=%GOOS% GOARCH=%GOARCH% CGO_ENABLED=%CGO_ENABLED%，纯 Go 实现，无需 gcc
pushd "%SCRIPT_DIR%"
set "GOOS=%GOOS%"
set "GOARCH=%GOARCH%"
set "CGO_ENABLED=%CGO_ENABLED%"
go build -trimpath -buildvcs=false -ldflags="-s -w" -o "%OUT_DIR%\commander-slave-windows.exe" .
set "RC=!ERRORLEVEL!"
popd
if not "!RC!"=="0" (
    echo [slave_windows][ERROR] 编译失败
    exit /b !RC!
)
copy /Y "%SCRIPT_DIR%\configs.yaml" "%OUT_DIR%\configs.yaml" >nul
echo [slave_windows] 完成：%OUT_DIR%\commander-slave-windows.exe
exit /b 0

:build_docker
where docker >nul 2>nul
if errorlevel 1 (
    echo [slave_windows][ERROR] 未找到 docker 命令，请安装 Docker Desktop
    exit /b 1
)
for /f "delims=" %%i in ('docker info --format "{{.OSType}}" 2^>nul') do set "DOCKER_OSTYPE=%%i"
if /I not "!DOCKER_OSTYPE!"=="windows" (
    echo [slave_windows][ERROR] 当前 Docker 引擎类型是 !DOCKER_OSTYPE!，构建 slave_windows 镜像需要 Windows 容器模式
    echo [slave_windows] 请在 Docker Desktop 中切换到 Windows containers 后重试
    exit /b 1
)
call :build_binary
if errorlevel 1 exit /b 1
echo [slave_windows] 构建 Windows 容器镜像：%IMAGE%，基础镜像 %WINDOWS_BASE%
docker build --build-arg "WINDOWS_BASE=%WINDOWS_BASE%" -f "%SCRIPT_DIR%\Dockerfile" -t "%IMAGE%" "%ROOT_DIR%"
if errorlevel 1 (
    echo [slave_windows][ERROR] Docker 镜像构建失败
    exit /b 1
)
echo [slave_windows] 完成：%IMAGE%
exit /b 0

:clean
if exist "%OUT_DIR%" rmdir /s /q "%OUT_DIR%"
echo [slave_windows] 已清理：%OUT_DIR%
exit /b 0

:usage
echo 用法：build.bat [binary^|docker^|clean^|help]
echo.
echo   binary  （默认）编译 Windows exe，纯 Go 实现，不需要 gcc
echo   docker          先编译 exe 再构建 Windows 容器镜像，需要 Docker Desktop Windows 容器模式
echo   clean           清理编译产物
echo.
echo 环境变量：GOOS GOARCH CGO_ENABLED OUT_DIR TAG IMAGE WINDOWS_BASE SKIP_GO_ENV_CHECK
exit /b 0

:usage_error
exit /b 1
