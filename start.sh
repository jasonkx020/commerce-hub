#!/usr/bin/env bash
set -euo pipefail

cd "$(dirname "$0")"

if ! command -v go >/dev/null 2>&1; then
  echo "未找到 go，请先安装 Go 并加入 PATH。" >&2
  exit 1
fi

if [[ ! -f .env ]]; then
  cp .env.example .env
  echo "已从 .env.example 生成 .env，请按需修改后再启动。"
  echo
fi

echo "commerce-hub"
echo "  配置: .env  （系统环境变量优先，不会被 .env 覆盖）"
echo "  后台地址在进程启动后打印，并写入 data/panel.path"
echo

exec go run ./cmd/server -env .env
