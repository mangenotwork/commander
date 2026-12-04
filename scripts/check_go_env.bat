@echo off
chcp 65001 >nul
setlocal

rem ==========================================================
rem Go 构建环境自检（Windows 版）
rem 检测项与 scripts/check_go_env.sh 一致：
rem   1. go 命令是否存在；
rem   2. GOROOT/VERSION 与 go 命令版本是否一致；
rem   3. GOROOT 中是否残留旧版本 Go 源码文件
rem      （会导致 stdlib 报 len8tab redeclared in this block，golang/go#60983）；
rem   4. 编译一次标准库 go build std 作为最终验证。
rem 退出码：0 正常；1 环境异常。
rem ==========================================================

set "CHECKLOG=%TEMP%\commander-goenv-check.log"

where go >nul 2>nul
if errorlevel 1 (
    echo [goenv][ERROR] 未找到 go 命令，请安装 Go 1.21+ 并加入 PATH
    exit /b 1
)

for /f "delims=" %%i in ('go version 2^>^&1') do set "GOVER=%%i"
echo [goenv] %GOVER%

for /f "delims=" %%i in ('go env GOROOT') do set "GOROOT=%%i"
if not exist "%GOROOT%" (
    echo [goenv][ERROR] GOROOT 不存在：%GOROOT%
    echo [goenv] 请干净重装 Go：删除旧的 GOROOT 目录后重新安装官方安装包。
    exit /b 1
)

for /f "delims=" %%i in ('go env GOVERSION 2^>nul') do set "GOVERSION=%%i"
if not "%GOVERSION%"=="" if exist "%GOROOT%\VERSION" (
    findstr /c:"%GOVERSION%" "%GOROOT%\VERSION" >nul 2>nul
    if errorlevel 1 (
        echo [goenv][WARN] go 命令版本 %GOVERSION% 与 %GOROOT%\VERSION 不一致，Go 安装可能不完整
    )
)

set "SYS_DIR=%GOROOT%\src\runtime\internal\sys"
if exist "%SYS_DIR%\intrinsics_common.go" (
    findstr /c:"len8tab" "%SYS_DIR%\intrinsics.go" >nul 2>nul
    if not errorlevel 1 (
        echo.
        echo [goenv][ERROR] 检测到 GOROOT 中残留旧版本 Go 源码文件：
        echo     %SYS_DIR%\intrinsics_common.go
        echo     新版 intrinsics.go 已包含 len8tab 等符号，两个文件同时编译会报：
        echo     runtime/internal/sys ... len8tab redeclared in this block
        echo.
        echo 修复方法：删除旧的 Go 安装目录后重新安装官方 Go，例如：
        echo     rmdir /s /q C:\Go
        echo     安装 https://go.dev/dl/ 中对应的 go1.25.x.windows-amd64.msi
        echo 或使用 Docker 构建：master\build.bat docker / slave_linux\build.bat docker
        echo 参考 https://github.com/golang/go/issues/60983
        exit /b 1
    )
)

echo [goenv] 编译标准库自检 ...
set "CGO_ENABLED=0"
go build std > "%CHECKLOG%" 2>&1
if errorlevel 1 (
    type "%CHECKLOG%"
    echo.
    echo [goenv][ERROR] 标准库编译失败，Go 安装环境异常，请干净重装 Go。
    del "%CHECKLOG%" >nul 2>nul
    exit /b 1
)
del "%CHECKLOG%" >nul 2>nul
echo [goenv] Go 环境自检通过：%GOROOT%
exit /b 0
