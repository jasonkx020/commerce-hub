#!/usr/bin/env bash
set -euo pipefail

cd "$(dirname "$0")"

if ! command -v go >/dev/null 2>&1; then
  echo "未找到 go，请先安装 Go 并加入 PATH。" >&2
  exit 1
fi

export COMMERCE_ADDR="${COMMERCE_ADDR:-:8080}"
export COMMERCE_PUBLIC_BASE="${COMMERCE_PUBLIC_BASE:-http://127.0.0.1:8080}"
export COMMERCE_ADMIN_PASSWORD="${COMMERCE_ADMIN_PASSWORD:-admin}"

echo "commerce-hub"
echo "  监听: ${COMMERCE_ADDR}"
echo "  官网: ${COMMERCE_PUBLIC_BASE}/memo(密笺)  /lumen(墨见)  /ime"
echo "  后台地址在进程启动后打印，并写入 data/panel.path"
echo

exec go run ./cmd/server
