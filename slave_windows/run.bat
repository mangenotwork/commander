@echo off
chcp 65001 >nul
setlocal enabledelayedexpansion

rem ==========================================================
rem slave_windows 一键运行脚本（Windows）
rem
rem 用法：
rem   run.bat           直接运行已编译的 exe（如果不存在则先自动编译）
rem   run.bat rebuild   强制重新编译后运行
rem   run.bat build     只编译，不运行
rem   run.bat help      查看帮助
rem
rem 说明：
rem   * slave_windows 已改为纯 Go 实现，不需要 cgo / gcc / MinGW；
rem   * 运行阶段不需要 Go 工具链，但程序从当前工作目录读取 configs.yaml；
rem     本脚本使用 dist\slave_windows\ 目录（build.bat 会把 configs.yaml 复制过去）。
rem ==========================================================

cd /d "%~dp0"
set "SCRIPT_DIR=%CD%"
for %%I in ("%SCRIPT_DIR%\..") do set "ROOT_DIR=%%~fI"
set "DIST_DIR=%ROOT_DIR%\dist\slave_windows"
set "EXE=%DIST_DIR%\commander-slave-windows.exe"

if /I "%~1"=="help" goto :usage
if /I "%~1"=="-h" goto :usage
if /I "%~1"=="--help" goto :usage
if /I "%~1"=="build" goto :build
if /I "%~1"=="rebuild" goto :build

rem 已有编译产物则直接运行，否则先编译
if exist "%EXE%" goto :run
goto :build

:build
echo [run] 编译 slave_windows（纯 Go 实现，无需 gcc）...
call "%SCRIPT_DIR%\build.bat" binary
if errorlevel 1 (
    echo [run][ERROR] 编译失败，请检查 Go 环境或 build.bat 输出
    exit /b 1
)
if /I "%~1"=="build" (
    echo [run] 编译完成：%EXE%
    exit /b 0
)

:run
if not exist "%EXE%" (
    echo [run][ERROR] 未找到可执行文件：%EXE%
    exit /b 1
)
echo [run] 启动 slave_windows：%EXE%
echo [run] 工作目录：%DIST_DIR%
cd /d "%DIST_DIR%"
"%EXE%"
exit /b %ERRORLEVEL%

:usage
echo 用法：run.bat [rebuild^|build^|help]
echo.
echo   run.bat           直接运行已编译的 exe（不存在时自动编译）
echo   run.bat rebuild   强制重新编译后运行
echo   run.bat build     只编译不运行
echo.
echo 说明：slave_windows 为纯 Go 实现，编译与运行都不需要 gcc/MinGW。
echo 配置文件：slave_windows\configs.yaml（重新编译时会被复制到 dist\slave_windows\）。
exit /b 0
