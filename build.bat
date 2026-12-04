@echo off
chcp 65001 >nul
setlocal enabledelayedexpansion

rem ==========================================================
rem 一键编译 / 构建 Docker 镜像（Windows）
rem
rem 用法：
rem   build.bat                         依次编译 master、slave_linux、slave_windows 二进制
rem                                     （其中 slave_linux 需要 Linux 交叉编译器或改用 docker 目标）
rem   build.bat docker                  构建 Docker 镜像（当前 Docker 引擎模式允许的组件）
rem   build.bat master                  只编译 master 二进制
rem   build.bat slave_linux docker      只构建 slave_linux 镜像
rem   build.bat slave_windows binary    只编译 slave_windows exe
rem   build.bat clean                   清理 dist 目录
rem
rem 各组件详细参数见各自目录下的 build.bat。
rem ==========================================================

cd /d "%~dp0"
set "ROOT_DIR=%CD%"

set "CMD=%~1"
if "%CMD%"=="" set "CMD=all"
set "SUB=%~2"

if /I "%CMD%"=="all" goto :build_binaries
if /I "%CMD%"=="docker" goto :build_docker
if /I "%CMD%"=="master" goto :run_component
if /I "%CMD%"=="slave_linux" goto :run_component
if /I "%CMD%"=="slave_windows" goto :run_component
if /I "%CMD%"=="clean" goto :clean
if /I "%CMD%"=="help" goto :usage
if /I "%CMD%"=="-h" goto :usage
if /I "%CMD%"=="--help" goto :usage
echo [build][ERROR] 未知参数：%CMD%
goto :usage_error

:build_binaries
set "FAILED="
call :run_one master binary
call :run_one slave_linux binary
call :run_one slave_windows binary
if defined FAILED (
    echo [build][ERROR] 以下组件编译失败：%FAILED%
    echo [build] 可单独执行对应目录的 build.bat 查看详细原因
    exit /b 1
)
echo [build] 全部编译完成，产物位于 %ROOT_DIR%\dist\
exit /b 0

:run_one
echo.
echo [build] ===== 构建 %~1 %~2 =====
call "%ROOT_DIR%\%~1\build.bat" %~2
if errorlevel 1 set "FAILED=%FAILED% %~1"
exit /b 0

:build_docker
where docker >nul 2>nul
if errorlevel 1 (
    echo [build][ERROR] 未找到 docker 命令，请先安装 Docker
    exit /b 1
)
for /f "delims=" %%i in ('docker info --format "{{.OSType}}" 2^>nul') do set "DOCKER_OSTYPE=%%i"
if not defined DOCKER_OSTYPE (
    echo [build][ERROR] 无法连接 Docker 或获取引擎类型，请确认 Docker 已启动
    exit /b 1
)
echo [build] 当前 Docker 引擎类型：!DOCKER_OSTYPE!
if /I "!DOCKER_OSTYPE!"=="windows" (
    echo [build] Windows 容器模式：只能构建 slave_windows 镜像，master / slave_linux 是 Linux 镜像
    call "%ROOT_DIR%\slave_windows\build.bat" docker
    if errorlevel 1 exit /b 1
    echo [build] 如需构建 master / slave_linux 镜像，请切换到 Docker Desktop 的 Linux containers 模式
) else (
    rem Linux 容器模式：构建 master 和 slave_linux 镜像，跳过 slave_windows
    call "%ROOT_DIR%\master\build.bat" docker
    if errorlevel 1 exit /b 1
    call "%ROOT_DIR%\slave_linux\build.bat" docker
    if errorlevel 1 exit /b 1
    echo [build] 跳过 slave_windows 镜像：需要在 Windows 容器模式或 Windows 宿主机上构建
)
echo [build] Docker 镜像构建完成
exit /b 0

:run_component
call "%ROOT_DIR%\%CMD%\build.bat" %SUB%
exit /b %ERRORLEVEL%

:clean
if exist "%ROOT_DIR%\dist" rmdir /s /q "%ROOT_DIR%\dist"
echo [build] 已清理：%ROOT_DIR%\dist
exit /b 0

:usage
echo 用法：build.bat [all^|docker^|master^|slave_linux^|slave_windows^|clean^|help] [binary^|docker^|clean]
echo.
echo   all     （默认）依次编译三个组件的二进制
echo   docker          按当前 Docker 引擎模式构建镜像
echo   master^|slave_linux^|slave_windows
echo                   只构建指定组件，第二个参数为 binary / docker / clean
echo   clean           清理 dist 目录
exit /b 0

:usage_error
exit /b 1
