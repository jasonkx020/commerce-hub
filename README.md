# commerce-hub

三产品统一商用官网与后台（Go）：密笺（cripta） / 墨见（Mojian） / YC 输入法。

- 产品中心: `/`
- 产品站: `/memo`（密笺） `/lumen`（墨见） `/ime`（含下载、购买、隐私、许可协议、支持）
- 后台地址由入口密钥派生，不使用固定路径。启动日志会打印，并写入 `data/panel.path`
- 支付确认后自动签发 `license.json`（当前为测试支付）；无 SMTP 时邮件写入 `data/mail-out`
- 安装包按 Windows / macOS / Linux 分别发布，历史可删；支持页可提交反馈

产品码与 URL 路径仍为 `memo` / `lumen` / `ime`，对外展示名分别为密笺（cripta）、墨见（Mojian）、YC 输入法。

## 本地开发运行

Windows 双击或在项目目录执行 `start.bat`。Linux / macOS / Git Bash：

```sh
chmod +x start.sh
./start.sh
```

脚本不会覆盖已设置的环境变量。也可手动：

```bat
cd commerce-hub
set COMMERCE_ADMIN_PASSWORD=换成强口令
set COMMERCE_ADMIN_ENTRY=换成至少16位的入口密钥
set COMMERCE_PUBLIC_BASE=http://127.0.0.1:8080
go run ./cmd/server
```

启动日志会打印：

- 各产品 `LICENSE_PUBKEY_HEX`（回填到客户端验签公钥）
- 后台地址 `panel https://…/xxxxxxxx`（同时写入 `data/panel.path`）

## 打包发布

发布物是**单一可执行文件**（`web/` 官网静态页通过 `go:embed` 打进二进制），运行时再读写 `data`。推荐用根目录 [Makefile](Makefile)（需已安装 `make`；Windows 也可用 `mingw32-make`）：

```sh
make help          # 查看目标
make run           # 本地 go run
make test          # 跑测试
make dist          # 当前平台：dist/ 下单一可执行文件
make dist-linux    # 交叉编译 Linux amd64
make dist-windows  # 交叉编译 Windows amd64
make clean         # 删除 dist/
```

无 `make` 时也可手动：

```bat
mkdir dist 2>nul
go build -o dist\commerce-hub.exe .\cmd\server
```

```sh
mkdir -p dist
go build -o dist/commerce-hub ./cmd/server
```

### 发布目录结构

```text
dist/
  commerce-hub.exe   # 或 Linux/macOS 下的 commerce-hub（已内嵌 web）
  data/              # 可不预先创建；首次启动自动生成
```

把可执行文件拷到服务器后启动即可，无需再附带 `web/` 目录。本地改页面不想每次重编时，可设 `COMMERCE_WEB_DIR` 指向磁盘上的 `web` 覆盖内嵌资源。

### 服务器启动示例

```bat
cd dist
set COMMERCE_ADDR=:8080
set COMMERCE_PUBLIC_BASE=https://你的域名
set COMMERCE_ADMIN_PASSWORD=强口令
set COMMERCE_ADMIN_ENTRY=至少16位的入口密钥
set COMMERCE_DATA_DIR=.\data
commerce-hub.exe
```

Linux：

```sh
cd dist
export COMMERCE_ADDR=:8080
export COMMERCE_PUBLIC_BASE=https://你的域名
export COMMERCE_ADMIN_PASSWORD='强口令'
export COMMERCE_ADMIN_ENTRY='至少16位的入口密钥'
export COMMERCE_DATA_DIR=./data
./commerce-hub
```

建议用 systemd、NSSM 或面板「守护进程」保活，工作目录设为可执行文件所在路径。

## 环境变量

| 变量 | 默认 | 说明 |
|------|------|------|
| `COMMERCE_ADDR` | `:8080` | 监听地址 |
| `COMMERCE_PUBLIC_BASE` | `http://127.0.0.1:8080` | 对外根 URL（下载链接、邮件内链接依赖此项，生产务必改成正式域名含 `https://`） |
| `COMMERCE_DATA_DIR` | `./data` | 数据目录 |
| `COMMERCE_WEB_DIR` | （空=内嵌） | 可选：用磁盘目录覆盖内嵌静态站，便于本地改页面 |
| `COMMERCE_ADMIN_PASSWORD` | `admin` | 后台登录口令；**仅首次创建管理员时写入库**，之后改环境变量不会改已有口令 |
| `COMMERCE_ADMIN_ENTRY` | （自动生成） | 后台入口密钥，至少 16 位；不设则写入 `data/panel.secret` 并沿用。公开路径为其 SHA-256 前 32 位十六进制 |
| `COMMERCE_MAIL_DRIVER` | `auto` | `auto` / `smtp` / `log` |
| `COMMERCE_SMTP_HOST` | 空 | SMTP 主机；与 From 配齐后 `auto` 走 SMTP |
| `COMMERCE_SMTP_PORT` | `587` | SMTP 端口 |
| `COMMERCE_SMTP_USER` | 空 | SMTP 用户名 |
| `COMMERCE_SMTP_PASS` | 空 | SMTP 密码 |
| `COMMERCE_SMTP_FROM` | `noreply@example.com` | 发件人 |

## 数据目录（勿对外暴露）

| 路径 | 内容 |
|------|------|
| `data/commerce.db` | SQLite（订单、许可、发布、反馈等） |
| `data/keys/` | 各产品 Ed25519 签名密钥 |
| `data/releases/` | 上传的安装包（按产品/系统存放） |
| `data/mail-out/` | 无 SMTP 时的邮件落盘 |
| `data/panel.secret` | 后台入口密钥（未设环境变量时） |
| `data/panel.path` | 启动后写出的完整后台 URL |

宝塔 / Nginx **不要**把网站根目录指到整个项目或 `data`。正确做法是反代到本进程端口。

## 反代（Nginx）

完整示例见：

- [deploy/nginx.commerce-hub.conf](deploy/nginx.commerce-hub.conf) — 独立站点（HTTP 跳转 HTTPS、SSL、反代、上传体积）
- [deploy/nginx.baota-location.conf](deploy/nginx.baota-location.conf) — 宝塔站点里替换 `location /` 用

要点：

1. 站点根目录**不要**指向本项目或 `data/`，只做反代到 `127.0.0.1:8080`（或你的 `COMMERCE_ADDR`）。
2. `client_max_body_size` 建议 ≥ `256m`，否则后台上传安装包会失败。
3. 反代启用 HTTPS 后，将 `COMMERCE_PUBLIC_BASE` 设为 `https://你的域名`（无尾斜杠）。
4. 修改配置后执行 `nginx -t` 再 reload。

## 后台与发布安装包

1. 打开启动日志或 `data/panel.path` 中的后台地址。
2. 使用 `COMMERCE_ADMIN_PASSWORD`（或首次写入库的口令）登录。
3. 在「发布」中选择产品、系统（Windows / macOS / Linux）、版本与安装包；同系统新版本会顶替该系统「最新」标记，历史可删除。
4. 官网下载页读取 `/api/v1/products/{code}/latest.json`，按系统展示下载入口。

## 许可自动签发

购买流程：下单 → 收银台确认（当前测试接口 `POST /api/v1/payments/mock/confirm`）→ 自动签名生成 `license.json` → 成功页下载，并尝试发信。

后台还可「赠送」或对订单「补签」。接入真实支付时，在支付成功回调中调用同一套履约逻辑即可。

## 产品对接（以密笺为例）

- 购买页: `{PUBLIC_BASE}/memo/buy`
- 最新发布: `{PUBLIC_BASE}/api/v1/products/memo/latest.json`（含 `platforms`）
- 下载: `{PUBLIC_BASE}/api/v1/products/memo/download/latest?os=windows|macos|linux`
- 反馈: `POST {PUBLIC_BASE}/api/v1/feedback`

墨见、输入法将路径中的 `memo` 换成 `lumen` / `ime`。
