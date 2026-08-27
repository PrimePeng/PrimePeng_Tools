# 万能工具箱管理后台 · 部署文档

适用于将本压缩包上传到 **Linux amd64** 服务器直接运行（无需安装 Go / Node）。

---

## 1. 目录结构

```
gongju-admin-release/
├── gongju-admin          # 后端可执行文件（Linux amd64，静态链接）
├── dist/                 # 前端构建产物（由后端直接 serve）
├── plugins/
│   ├── bin/              # 插件二进制（watermark-remover / example）
│   ├── manifest.json     # 插件注册表
│   └── data/             # 插件各自的 SQLite 数据文件
├── uploads/              # 用户上传文件（首次上传时自动创建，需持久化）
├── env.example           # 配置模板
├── start.sh              # 启动脚本
└── README_部署.md        # 本文档
```

> 前端与后端由同一进程（`:PORT`）同源提供服务，无需单独部署 Nginx 反代前端。

---

## 2. 环境要求

- Linux x86_64（amd64）服务器
- MySQL 5.7+ / 8.0+（程序使用 `utf8mb4`）
- 无需安装 Go / Node（二进制已编译好）

---

## 3. 部署步骤

1. 上传 `gongju-admin-release/` 目录到服务器（建议 `/opt/gongju-admin`）。
2. `cd /opt/gongju-admin`
3. `cp env.example .env`
4. 编辑 `.env`：填写 MySQL 连接信息（`DB_HOST` / `DB_USER` / `DB_PASS` / `DB_NAME`），并把 `JWT_SECRET` 改成随机长字符串。
5. 在 MySQL 中创建数据库（字符集必须 utf8mb4）：
   ```sql
   CREATE DATABASE gongju_admin CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;
   ```
6. 赋予执行权限并启动：
   ```bash
   chmod +x gongju-admin start.sh
   ./start.sh
   ```
7. 浏览器访问 `http://服务器IP:8080`。
8. 默认管理员账号：**admin / admin123**（首次启动自动创建，请及时修改密码）。

---

## 4. 数据库说明

- **主程序数据**（管理员、工具、分类、用户、插件设置）全部存于 MySQL 的 `gongju_admin` 库，首次启动自动建表（`AutoMigrate`）。
- **插件**（如 watermark-remover）各自拥有独立的 SQLite 数据文件（`plugins/data/<name>.db`），与 MySQL 解耦，无需额外配置。
- **用户上传文件**保存在 `UPLOAD_DIR` 指定的目录，默认是运行目录下的 `uploads/`。当前头像位于 `UPLOAD_DIR/avatars/`，数据库只保存 `/uploads/avatars/<filename>` 形式的公开访问路径。
- 当前为「从零开始」部署：首次启动会 Seed 默认管理员 `admin/admin123` 与演示数据。若需保留开发环境已有数据，请另行迁移，本包不含迁移脚本。

### MySQL 切换原理（供参考）
后端 `internal/pkg/db.go` 中已内置切换逻辑：
- `DB_DRIVER=sqlite`（默认）：使用纯 Go 的 `glebarez/sqlite`，零配置。
- `DB_DRIVER=mysql`：使用 `gorm.io/driver/mysql`，DSN 为
  `<user>:<pass>@tcp(<host>:<port>)/<db>?charset=utf8mb4&parseTime=True&loc=Local`。
线上已按 MySQL 配置，无需改代码。

---

## 5. 配置项（.env）

| 变量 | 默认值 | 说明 |
| --- | --- | --- |
| `PORT` | `8080` | 服务端口（前端+后端同源） |
| `JWT_SECRET` | — | JWT 签名密钥，**生产务必改** |
| `DB_DRIVER` | `sqlite` | 设为 `mysql` 启用 MySQL |
| `DB_HOST` | `127.0.0.1` | MySQL 主机 |
| `DB_PORT` | `3306` | MySQL 端口 |
| `DB_USER` | `root` | MySQL 用户 |
| `DB_PASS` | — | MySQL 密码 |
| `DB_NAME` | `gongju_admin` | MySQL 库名 |
| `DIST_DIR` | `dist` | 前端产物目录（相对工作目录） |
| `UPLOAD_DIR` | `uploads` | 用户上传文件目录；相对路径以程序工作目录为基准 |
| `PLUGINS_ENABLED` | `true` | 插件系统总开关 |
| `PLUGINS_DIR` | `plugins/bin` | 插件二进制目录 |
| `PLUGINS_AUTO_BUILD` | `false` | 启动是否自动编译插件源码 |

### UPLOAD_DIR 持久化

- 生产环境必须持久化整个 `UPLOAD_DIR`，不能只备份 MySQL。否则数据库中的头像路径仍存在，但公开读取接口会返回 404。
- 直接部署时可保留默认值 `UPLOAD_DIR=uploads`，升级覆盖程序时不要删除 `/opt/gongju-admin/uploads/`。建议将该目录与 MySQL 一并纳入备份。
- 也可设置绝对路径，例如 `UPLOAD_DIR=/var/lib/gongju-admin/uploads`。运行用户必须对该目录具有读写权限：
  ```bash
  sudo mkdir -p /var/lib/gongju-admin/uploads
  sudo chown -R www-data:www-data /var/lib/gongju-admin/uploads
  ```
- 使用 Docker 或其他临时文件系统部署时，必须将 `UPLOAD_DIR` 挂载到宿主持久卷。多实例部署时应让所有实例共享同一上传目录，或改用共享对象存储，否则不同实例读取头像会出现 404。
- `/uploads/avatars/<filename>` 由后端直接公开读取；使用 Nginx 按本文示例代理全部请求时无需额外配置 `/uploads` location。

---

## 6. 反向代理（可选）

默认单进程同源（前端 + 后端都在 `:PORT`）。如需用 Nginx 暴露 80/443，无需为 `/api` 单独配置（后端已统一处理）：

```nginx
server {
  listen 80;
  server_name your.domain.com;
  location / {
    proxy_pass http://127.0.0.1:8080;
    proxy_set_header Host $host;
    proxy_set_header X-Real-IP $remote_addr;
    proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
  }
}
```

---

## 7. 进程守护（建议）

生产环境建议用 systemd / supervisor 守护 `./start.sh`。示例 systemd unit（`/etc/systemd/system/gongju-admin.service`）：

```ini
[Unit]
Description=Gongju Admin
After=network.target mysql.service

[Service]
WorkingDirectory=/opt/gongju-admin
ExecStart=/opt/gongju-admin/start.sh
Restart=on-failure
User=www-data

[Install]
WantedBy=multi-user.target
```

---

## 8. 重新编译其他平台

如需其他平台二进制（如 Linux arm64 / macOS / Windows），在源码目录执行交叉编译：

```bash
# 后端
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -o gongju-admin ./backend

# 插件（按需）
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -o plugins/bin/watermark-remover ./backend/plugins/watermark-remover
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -o plugins/bin/example ./backend/plugins/example

# 前端（始终在本地构建，与平台无关）
cd frontend && npm run build
```

> 所有二进制均使用 `CGO_ENABLED=0` 静态链接，避免目标机 glibc 版本差异。

---

## 9. 版本信息

- 后端：Go + Gin + GORM
- 前端：Vue 3 + Vite + Pinia
- 内置插件：`watermark-remover`（多平台无水印解析：抖音 / TikTok / B 站 / 小红书）

---

## 10. 插件异常排查 & 已知修复

### 本包已修复：`Reload` 失败导致插件消失
早期版本在「重新加载」单个插件时，会先从内存把插件删除、再尝试重启；一旦重启失败（例如临时缺少二进制、端口占用等），插件就会**直接从列表消失且无法恢复**。
**本包已修复**：重载失败时插件**保留在列表**、状态标记为 `error`，并在错误信息中给出原因（如「二进制缺失」「gRPC 握手超时」），其余插件不受影响。修复后再次重新加载即可恢复。

### 插件显示 `error` 时怎么看原因
- 管理后台「插件管理」列表中，`error` 插件的「错误」列会显示具体原因。
- 或看后端启动/运行日志（`start.sh` 会输出到控制台，用 systemd 时 `journalctl -u gongju-admin`）。
- 常见原因与处理：
  - `二进制缺失 / no such file`：检查 `plugins/bin/<name>` 是否存在且可执行（`chmod +x`）。
  - `gRPC 握手超时 / 插件进程退出`：插件启动崩溃，通常是插件自身 panic；看日志中是否有插件 panic 栈。
  - `打开插件数据库失败`：宿主会自动创建 `plugins/data/` 目录，一般无需手动处理；若目录所在磁盘只读会报此错。

### 启动后所有插件都异常？
1. 确认 `plugins/bin/` 下两个二进制都在、且 `chmod +x`。
2. 确认 `plugins/manifest.json` 中注册的插件名与 `plugins/bin/` 下的文件名一致（本包为 `watermark-remover` 与 `example`）。
3. 确认运行目录是 `release/` 根目录（`.env` / `dist` / `plugins` 都在同层），`start.sh` 已 `cd` 到脚本所在目录。
4. 若仍异常，贴出后端日志中 `plugin` 相关报错，按上面「错误原因」定位。

