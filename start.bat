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

if not exist ".env" (
  copy /Y ".env.example" ".env" >nul
  echo 已从 .env.example 生成 .env，请按需修改后再启动。
  echo.
)

echo commerce-hub
echo   配置: .env  （系统环境变量优先，不会被 .env 覆盖）
echo   后台地址在进程启动后打印，并写入 data\panel.path
echo.

go run ./cmd/server -env .env
set "ERR=%ERRORLEVEL%"
if not "%ERR%"=="0" (
  echo.
  echo 启动失败，错误码 %ERR%
  pause
)
exit /b %ERR%
