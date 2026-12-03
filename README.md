# commerce-hub

三产品统一官网与后台（Go）：密笺（cripta） / 墨见（Mojian） / YC 输入法。

- 产品中心: `/`
- 产品站: `/memo`（密笺） `/lumen`（墨见） `/ime`（含下载、隐私、使用协议、支持）
- **当前全部功能免费**，官网已取消许可购买入口；`/{product}/buy` 会跳转到下载页
- 后台地址由入口密钥派生，不使用固定路径。启动日志会打印，并写入 `data/panel.path`
- 安装包按 Windows / macOS / Linux 分别发布，历史可删；支持页可提交反馈，后台保留不可变的处理审计记录
- 官网浏览与安装包下载会记录 IP、时间，后台「统计」可查看
- 后台仍保留订单/许可/赠送能力，供日后收费策略启用；无 SMTP 时邮件写入 `data/mail-out`

产品码与 URL 路径仍为 `memo` / `lumen` / `ime`，对外展示名分别为密笺（cripta）、墨见（Mojian）、YC 输入法。

## 本地开发运行

复制示例环境变量后按需修改，再启动：

```sh
cp .env.example .env   # Windows: copy .env.example .env
```

Windows 也可双击 `start.bat`（没有 `.env` 时会自动复制示例）。Linux / macOS / Git Bash：

```sh
chmod +x start.sh
./start.sh
```

或手动：

```sh
go run ./cmd/server -env .env
```

启动日志会打印：

- 加载的 `.env` 路径（若存在）
- 各产品 `LICENSE_PUBKEY_HEX`（回填到客户端验签公钥）
- 后台地址 `panel https://…/xxxxxxxx`（同时写入 `data/panel.path`）

## 环境变量（.env）

默认读取工作目录下的 `.env`（也可用 `-env` 或 `COMMERCE_ENV_FILE` 指定路径）。**进程里已存在的同名变量不会被 `.env` 覆盖**。完整示例见 [.env.example](.env.example)：

| 变量 | 默认 | 说明 |
|------|------|------|
| `COMMERCE_ADDR` | `:8080` | 监听地址 |
| `COMMERCE_PUBLIC_BASE` | `http://127.0.0.1:8080` | 对外根 URL（下载链接、邮件内链接依赖此项，生产务必改成正式域名含 `https://`） |
| `COMMERCE_DATA_DIR` | `./data` | 数据目录 |
| `COMMERCE_WEB_DIR` | （空=内嵌） | 可选：用磁盘目录覆盖内嵌静态站 |
| `COMMERCE_ADMIN_PASSWORD` | `admin` | 后台登录口令；**仅首次创建管理员时写入库** |
| `COMMERCE_ADMIN_ENTRY` | （空则自动生成） | 后台入口密钥，至少 16 位；空则写入 `data/panel.secret` 并沿用 |
| `COMMERCE_MAIL_DRIVER` | `auto` | `auto` / `smtp` / `log` |
| `COMMERCE_SMTP_HOST` | 空 | SMTP 主机；与 From 配齐后 `auto` 走 SMTP |
| `COMMERCE_SMTP_PORT` | `587` | SMTP 端口 |
| `COMMERCE_SMTP_USER` | 空 | SMTP 用户名 |
| `COMMERCE_SMTP_PASS` | 空 | SMTP 密码 |
| `COMMERCE_SMTP_FROM` | `noreply@example.com` | 发件人 |

## 打包发布

发布物是**单一可执行文件**（`web/` 已嵌入）+ `.env.example`，运行时再读写 `data`。推荐用根目录 [Makefile](Makefile)（需已安装 `make`；Windows 也可用 `mingw32-make`）：

```sh
make help          # 查看目标
make run           # 本地 go run
make test          # 跑测试
make dist          # 当前平台：dist/ 可执行文件 + .env.example
make dist-linux    # 交叉编译 Linux amd64
make dist-windows  # 交叉编译 Windows amd64
make clean         # 删除 dist/
```

无 `make` 时也可手动：

```bat
mkdir dist 2>nul
go build -o dist\commerce-hub.exe .\cmd\server
copy .env.example dist\
```

```sh
mkdir -p dist
go build -o dist/commerce-hub ./cmd/server
cp .env.example dist/
```

### 发布目录结构

```text
dist/
  commerce-hub.exe   # 或 Linux/macOS 下的 commerce-hub（已内嵌 web）
  .env.example       # 复制为 .env 后修改
  .env               # 你自己创建；勿提交含真实口令的文件
  data/              # 可不预先创建；首次启动自动生成
```

### 服务器启动示例

```bat
cd dist
copy .env.example .env
notepad .env
commerce-hub.exe -env .env
```

Linux：

```sh
cd dist
cp .env.example .env
# 编辑 COMMERCE_PUBLIC_BASE / COMMERCE_ADMIN_PASSWORD / COMMERCE_ADMIN_ENTRY 等
./commerce-hub -env .env
```

建议用 systemd、NSSM 或面板「守护进程」保活，工作目录设为可执行文件所在路径。

**生产部署与排障**见完整运维指南：[deploy/OPS.md](deploy/OPS.md)（含 systemd 单元、备份恢复、升级与常见问题）。示例单元文件：[deploy/commerce-hub.service](deploy/commerce-hub.service)。

## 数据目录（勿对外暴露）

| 路径 | 内容 |
|------|------|
| `data/commerce.db` | SQLite（订单、许可、发布、反馈等） |
| `data/keys/` | 各产品 Ed25519 签名密钥 |
| `data/releases/` | 上传的安装包（按产品/系统存放） |
| `data/mail-out/` | 无 SMTP 时的邮件落盘 |
| `data/panel.secret` | 后台入口密钥（未设 `COMMERCE_ADMIN_ENTRY` 时） |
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

## 许可与收费说明

官网面向用户的路径以**免费下载使用**为准，不再展示购买入口。后台仍可对订单「赠送 / 补签」签发 `license.json`（测试支付接口仍保留，供日后接入收费）。盈利方式待后续规划。

## 产品对接（以密笺为例）

- 产品页: `{PUBLIC_BASE}/memo`
- 下载页: `{PUBLIC_BASE}/memo/download`
- 最新发布: `{PUBLIC_BASE}/api/v1/products/memo/latest.json`（含 `platforms`）
- 下载: `{PUBLIC_BASE}/api/v1/products/memo/download/latest?os=windows|macos|linux`
- 反馈: `POST {PUBLIC_BASE}/api/v1/feedback`

墨见、输入法将路径中的 `memo` 换成 `lumen` / `ime`。
