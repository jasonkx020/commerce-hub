# commerce-hub 运维指南

面向生产部署：打包、环境变量、进程保活、反代、备份与排障。开发说明见仓库根目录 [README.md](../README.md)。

## 1. 发布物

构建（在构建机上）：

```sh
make dist-linux    # → dist/commerce-hub + dist/.env.example
# 或
make dist-windows  # → dist/commerce-hub.exe + dist/.env.example
```

拷到服务器的建议布局：

```text
/opt/commerce-hub/          # 或 Windows 任意目录
  commerce-hub              # 可执行文件（已内嵌 web）
  .env                      # 由 .env.example 复制后修改（勿入库）
  .env.example
  data/                     # 运行时数据；首次启动可自动创建
```

升级时一般只替换可执行文件，**保留整个 `data/` 与 `.env`**。

## 2. 生产环境变量清单

复制示例后编辑：

```sh
cp .env.example .env
```

| 变量 | 生产建议 |
|------|----------|
| `COMMERCE_ADDR` | 仅本机反代时用 `127.0.0.1:8080`，避免直接对公网 |
| `COMMERCE_PUBLIC_BASE` | 必须为对外 HTTPS 根，如 `https://shop.example.com`（无尾斜杠） |
| `COMMERCE_DATA_DIR` | 建议绝对路径，如 `/opt/commerce-hub/data` |
| `COMMERCE_ADMIN_PASSWORD` | 强口令；**仅首次建库时生效**，之后改 `.env` 不会改库内口令 |
| `COMMERCE_ADMIN_ENTRY` | ≥16 位随机串并固定写入 `.env`；勿用示例文案 |
| `COMMERCE_MAIL_DRIVER` | 正式发信：配齐 SMTP 后用 `auto` 或 `smtp` |
| `COMMERCE_SMTP_*` | 主机、端口、账号、密码、`FROM` |
| `COMMERCE_WEB_DIR` | 生产留空（使用内嵌页面） |

说明：

- 启动默认读工作目录 `.env`，也可用 `-env /path/to/.env` 或 `COMMERCE_ENV_FILE`。
- **进程里已有的同名环境变量不会被 `.env` 覆盖**（适合 systemd / 面板注入密钥）。
- 后台公开路径由 `COMMERCE_ADMIN_ENTRY`（或 `data/panel.secret`）派生；启动日志与 `data/panel.path` 会写出完整 URL。

## 3. 启动与保活

### 前台试跑

```sh
cd /opt/commerce-hub
./commerce-hub -env .env
```

确认日志中有：`env …`、`LICENSE_PUBKEY_HEX`、`panel https://…`、`listening on …`。

### Linux：systemd

1. 创建用户与目录（示例）：

```sh
sudo useradd -r -s /usr/sbin/nologin commerce
sudo mkdir -p /opt/commerce-hub
sudo chown -R commerce:commerce /opt/commerce-hub
```

2. 放入二进制与 `.env`，按需修改 [commerce-hub.service](commerce-hub.service) 中的路径与用户。

3. 安装并启动：

```sh
sudo cp deploy/commerce-hub.service /etc/systemd/system/
sudo systemctl daemon-reload
sudo systemctl enable --now commerce-hub
sudo systemctl status commerce-hub
journalctl -u commerce-hub -f
```

### Windows

- 面板「守护进程 / 进程守护」：工作目录设为程序所在目录，启动命令例如  
  `C:\apps\commerce-hub\commerce-hub.exe -env C:\apps\commerce-hub\.env`
- 或使用 [NSSM](https://nssm.cc/) 注册服务，Application 指向 exe，AppDirectory 指向该目录，Arguments 为 `-env .env`。

## 4. 反代（Nginx / 宝塔）

**禁止**把站点「网站根目录」指到项目或 `data/`。只反代到本机端口。

配置示例：

- [nginx.commerce-hub.conf](nginx.commerce-hub.conf) — 独立站点（HTTP→HTTPS、SSL、反代）
- [nginx.baota-location.conf](nginx.baota-location.conf) — 宝塔站点内替换 `location /`

要点：

1. `proxy_pass` 到 `COMMERCE_ADDR`（如 `http://127.0.0.1:8080`）。
2. `client_max_body_size` ≥ `256m`（后台上传安装包）。
3. HTTPS 生效后，`.env` 中 `COMMERCE_PUBLIC_BASE` 必须是 `https://你的域名`（邮件、`panel.path` 等仍用该值）。
4. 官网/API 返回的 `download_url`、`pay_url` 会按请求的 `Host` / `X-Forwarded-Host` 与 `X-Forwarded-Proto` 拼装（反代需按示例转发这些头）。
5. 改完执行 `nginx -t` 再 reload。

自检：

```sh
curl -sI https://你的域名/
curl -s https://你的域名/api/v1/products/memo/latest.json
```

## 5. 日常运维

### 打开后台

1. 查看 `data/panel.path` 或启动日志中的 `panel …` 行。  
2. 用首次写入的管理员口令登录（与当前 `.env` 中密码可能已不一致，以库为准）。  
3. 常用：发布安装包（按产品 × 系统）、反馈；订单/许可/赠送仍可用，但**官网已取消购买入口**（当前对外全部免费）。  
4. 反馈处理：标记「已处理」可填备注；每条反馈的「历史」为只增不改的审计时间线（提交 / 状态变更 / 操作者 / 备注），勿手工改库抹除。  
5. 统计：后台「统计」查看官网浏览与安装包下载记录（IP、时间、路径/版本等）；反代需转发 `X-Forwarded-For` / `X-Real-IP`。

### 发布客户端安装包

后台「发布」：选产品、`os`（windows / macos / linux）、版本号、上传文件。同系统新版本会成为该系统「最新」；错误包可删除。官网下载走：

`/api/v1/products/{memo|lumen|ime}/latest.json`  
`/api/v1/products/.../download/latest?os=...`

### 邮件

- 未配 SMTP：`COMMERCE_MAIL_DRIVER=log`（或 `auto` 且无 host）时，邮件写入 `data/mail-out/`。  
- 配好 SMTP 后重启进程；失败可在后台对订单「重发邮件」。

### 改管理员口令

改 `.env` **不会**更新已有库口令。需要重置时：停服 → 备份 → 用 SQLite 工具修改 `admins` 表哈希，或在维护窗口清库重建（会丢业务数据，仅适合空库）。生产建议首次启动前就把强口令写进 `.env`。

### 轮换后台入口密钥

更改 `COMMERCE_ADMIN_ENTRY`（或删除并重建 `data/panel.secret`）会使**公开后台 URL 整体变化**。改完重启，把新地址从日志 / `panel.path` 同步给运维人员；旧书签失效。

## 6. 备份与恢复

停服或保证文件一致后备份整个数据目录：

```text
data/commerce.db      # 订单、许可、发布元数据、反馈、管理员
data/keys/            # 签名私钥；丢失则无法签发与已有客户端公钥体系一致的许可
data/releases/        # 安装包实体文件
data/panel.secret     # 若未使用 .env 中的 ADMIN_ENTRY
.env                  # 配置（单独安全存放）
```

恢复：停服 → 覆盖回 `data/`（及 `.env`）→ 再启动。  
`keys/` 与库中已签发许可必须成对保留；只恢复库不恢复密钥会导致验签失败。

建议定期（如每日）拷贝 `data/` 到异机；安装包体积大时可对 `releases/` 单独策略。

## 7. 升级步骤

1. 备份 `data/` 与 `.env`。  
2. `systemctl stop commerce-hub`（或停 NSSM/面板守护）。  
3. 替换 `commerce-hub`（或 `.exe`）；勿删 `data/`。  
4. 核对 `.env` 是否仍满足新版本要求（一般兼容）。  
5. 启动并看日志；抽查首页、下载 latest、后台登录。

回滚：停服 → 换回旧二进制 → 如有 schema 不兼容再恢复备份的 `data/` → 启动。

## 8. 排障

| 现象 | 排查 |
|------|------|
| 页面 502 | 进程是否在听；Nginx upstream 端口是否与 `COMMERCE_ADDR` 一致 |
| 下载 API 仍是 localhost | 反代未传 `Host`/`X-Forwarded-*`，或直连时请求 Host 仍是内网 |
| 邮件/panel.path 是 localhost | `.env` 中 `COMMERCE_PUBLIC_BASE` 未改成公网 HTTPS |
| 上传安装包 413 | Nginx `client_max_body_size` 过小 |
| 找不到后台 | 看 `data/panel.path`；确认未把旧入口密钥改掉 |
| 改密码无效 | 口令仅首次建库写入；见上文「改管理员口令」 |
| 官网仍是旧页面 | 生产应使用内嵌 web；确认未误设 `COMMERCE_WEB_DIR` 指向旧目录 |
| 许可验签失败 | 是否更换过 `data/keys/`；客户端公钥是否与启动日志 `LICENSE_PUBKEY_HEX` 一致 |
| 邮件没有 | 查 SMTP；或看 `data/mail-out/`；后台可重发 |

日志：

```sh
journalctl -u commerce-hub -n 200 --no-pager
```

## 9. 安全要点

- 不要把 `data/`、`.env`、密钥目录映射为静态站点目录。  
- 后台路径不公开宣传；依赖入口密钥派生，仍需 HTTPS + 强口令。  
- 防火墙仅放行 80/443；应用端口只绑 `127.0.0.1` 更佳。  
- `.env`、备份包限制权限（如 `chmod 600`），勿提交到 Git。
