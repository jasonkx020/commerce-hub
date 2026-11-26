@echo off
chcp 65001 >nul
setlocal
cd /d "%~dp0"

where go >nul 2>&1
if errorlevel 1 (
  echo 未找到 go，请先安装 Go 并加入 PATH。
  pause
  exit /b 1
)

if not defined COMMERCE_ADDR set "COMMERCE_ADDR=:8080"
if not defined COMMERCE_PUBLIC_BASE set "COMMERCE_PUBLIC_BASE=http://127.0.0.1:8080"
if not defined COMMERCE_ADMIN_PASSWORD set "COMMERCE_ADMIN_PASSWORD=admin"

echo commerce-hub
echo   监听: %COMMERCE_ADDR%
echo   官网: %COMMERCE_PUBLIC_BASE%/memo(密笺)  /lumen(墨见)  /ime
echo   后台地址在进程启动后打印，并写入 data\panel.path
echo.

go run ./cmd/server
set "ERR=%ERRORLEVEL%"
if not "%ERR%"=="0" (
  echo.
  echo 启动失败，错误码 %ERR%
  pause
)
exit /b %ERR%
