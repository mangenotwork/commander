@echo off
chcp 65001 >nul
setlocal enabledelayedexpansion

rem ==========================================================
rem master 编译 / Docker 镜像构建脚本（Windows）
rem
rem 用法：
rem   build.bat            编译 master 二进制（默认 windows/amd64，纯 Go 无 cgo）
rem   build.bat binary     同上
rem   build.bat docker     构建 Docker 镜像（Linux 容器，需要 Docker Desktop Linux 模式）
rem   build.bat clean      清理编译产物
rem
rem 可用环境变量：GOOS GOARCH OUT_DIR TAG IMAGE GO_IMAGE GOPROXY SKIP_GO_ENV_CHECK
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
if not defined IMAGE set "IMAGE=commander/master:%TAG%"
if not defined GO_IMAGE set "GO_IMAGE=golang:1.25-bookworm"
if not defined GOPROXY set "GOPROXY=https://goproxy.cn,direct"
if not defined OUT_DIR set "OUT_DIR=%ROOT_DIR%\dist\master"

if /I "%TARGET%"=="binary" goto :build_binary
if /I "%TARGET%"=="bin" goto :build_binary
if /I "%TARGET%"=="docker" goto :build_docker
if /I "%TARGET%"=="clean" goto :clean
if /I "%TARGET%"=="help" goto :usage
if /I "%TARGET%"=="-h" goto :usage
if /I "%TARGET%"=="--help" goto :usage
echo [master][ERROR] 未知参数：%TARGET%
goto :usage_error

:check_go
where go >nul 2>nul
if errorlevel 1 (
    echo [master][ERROR] 未找到 go 命令，请安装 Go 1.21+ 并加入 PATH
    exit /b 1
)
if /I "%SKIP_GO_ENV_CHECK%"=="1" exit /b 0
call "%ROOT_DIR%\scripts\check_go_env.bat"
if errorlevel 1 (
    echo [master][ERROR] Go 环境自检失败，请按上方提示修复，或设置 SKIP_GO_ENV_CHECK=1 跳过
    exit /b 1
)
exit /b 0

:build_binary
call :check_go
if errorlevel 1 exit /b 1
if not exist "%OUT_DIR%" mkdir "%OUT_DIR%"
set "BIN_EXT="
if /I "%GOOS%"=="windows" set "BIN_EXT=.exe"
echo [master] 编译 master：GOOS=%GOOS% GOARCH=%GOARCH% CGO_ENABLED=%CGO_ENABLED%
pushd "%SCRIPT_DIR%"
set "GOOS=%GOOS%"
set "GOARCH=%GOARCH%"
set "CGO_ENABLED=%CGO_ENABLED%"
go build -trimpath -buildvcs=false -ldflags="-s -w" -o "%OUT_DIR%\commander-master%BIN_EXT%" .
set "RC=!ERRORLEVEL!"
popd
if not "!RC!"=="0" (
    echo [master][ERROR] 编译失败
    exit /b !RC!
)
copy /Y "%SCRIPT_DIR%\configs.yaml" "%OUT_DIR%\configs.yaml" >nul
if exist "%OUT_DIR%\views" rmdir /s /q "%OUT_DIR%\views"
if exist "%OUT_DIR%\static" rmdir /s /q "%OUT_DIR%\static"
xcopy /E /I /Y "%SCRIPT_DIR%\views" "%OUT_DIR%\views" >nul
if errorlevel 1 (
    echo [master][ERROR] 复制 views 目录失败
    exit /b 1
)
xcopy /E /I /Y "%SCRIPT_DIR%\static" "%OUT_DIR%\static" >nul
if errorlevel 1 (
    echo [master][ERROR] 复制 static 目录失败
    exit /b 1
)
echo [master] 完成：%OUT_DIR%\commander-master%BIN_EXT%
exit /b 0

:build_docker
where docker >nul 2>nul
if errorlevel 1 (
    echo [master][ERROR] 未找到 docker 命令，请先安装 Docker
    exit /b 1
)
echo [master] 构建 Docker 镜像：%IMAGE%，Go 基础镜像 %GO_IMAGE%
docker build --build-arg "GO_IMAGE=%GO_IMAGE%" --build-arg "GOPROXY=%GOPROXY%" -f "%SCRIPT_DIR%\Dockerfile" -t "%IMAGE%" "%ROOT_DIR%"
if errorlevel 1 (
    echo [master][ERROR] Docker 镜像构建失败
    exit /b 1
)
echo [master] 完成：%IMAGE%
exit /b 0

:clean
if exist "%OUT_DIR%" rmdir /s /q "%OUT_DIR%"
echo [master] 已清理：%OUT_DIR%
exit /b 0

:usage
echo 用法：build.bat [binary^|docker^|clean^|help]
echo.
echo   binary  （默认）编译 master 二进制，默认 windows/amd64
echo   docker          构建 Docker 镜像，需要 Docker Desktop 处于 Linux 容器模式
echo   clean           清理编译产物
echo.
echo 环境变量：GOOS GOARCH OUT_DIR TAG IMAGE GO_IMAGE GOPROXY SKIP_GO_ENV_CHECK
exit /b 0

:usage_error
exit /b 1
