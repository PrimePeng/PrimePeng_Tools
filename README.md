# 万能工具箱管理后台（PrimePeng_Tools）

面向「万能工具箱」小程序的**管理后台**。后端用 Go（Gin + GORM）提供 API 与鉴权，前端用 Vue 3 + Vite 构建、由后端同源托管；另含一个 gRPC 插件（多平台无水印解析）。

> 仓库：`PrimePeng/PrimePeng_Tools`（公开）

---

## 技术栈

| 维度 | 选型 |
|---|---|
| 后端 | Go 1.23+ · Gin 1.10 · GORM 1.25 |
| 数据库 | SQLite（纯 Go `glebarez/sqlite`，无 CGO）/ MySQL 驱动预留 |
| 鉴权 | JWT v5（`golang-jwt`）+ bcrypt 密码哈希 |
| 前端 | Vue 3 · Vite · TypeScript · Pinia |
| 插件 | gRPC 插件架构（`watermark-remover`：抖音 / TikTok / B 站 / 小红书 无水印解析） |

---

## 目录结构

```
.
├── backend/              # Go 后端（API + 鉴权 + 插件宿主）
│   ├── main.go
│   ├── config/           # 运行配置（端口 / JWT / DB 驱动切换）
│   └── internal/         # model / handler / middleware / pkg / router / service
├── frontend/             # Vue3 + Vite 前端
│   └── src/
├── release/              # 发布包（后端二进制 + 前端 dist + 插件 + 部署文档）
│   └── README_部署.md     # 服务器部署说明
└── .gitignore
```

> 说明：`frontend/dist`、`backend/*.db`、`.env`、插件编译二进制、`*.tar.gz/*.zip`、`.workbuddy/` 等均已纳入 `.gitignore`，**不会入库**。

---

## 快速开始（本地开发）

### 后端

```bash
cd backend
cp .env.example .env        # 按需修改（默认 SQLite，零配置即可跑）
go run .                    # 默认监听 :8080
```

首次启动自动建库并播种：

- 超级管理员：**admin / admin123**（请及时修改密码）
- 演示数据：5 分类 + 5 工具 + 3 接口

### 前端

```bash
cd frontend
npm install
npm run dev                 # Vite 开发服务器，默认 :5173
```

前端开发模式通过代理把 `/api` 转发到后端 `:8080`。生产构建产物 `frontend/dist` 由后端 `DIST_DIR` 直接托管（前后端同源）。

---

## 配置（`.env` 关键项）

| 变量 | 默认值 | 说明 |
|---|---|---|
| `PORT` | `8080` | 服务端口（前后端同源） |
| `JWT_SECRET` | — | JWT 签名密钥，**生产务必改** |
| `DB_DRIVER` | `sqlite` | 设为 `mysql` 启用 MySQL |
| `DB_HOST` / `DB_PORT` / `DB_USER` / `DB_PASS` / `DB_NAME` | — | MySQL 连接信息 |
| `DIST_DIR` | `dist` | 前端产物目录 |
| `UPLOAD_DIR` | `uploads` | 用户上传目录（需持久化） |
| `PLUGINS_ENABLED` / `PLUGINS_DIR` | `true` / `plugins/bin` | 插件开关与目录 |

---

## 部署到服务器

发布包已交叉编译为 **Linux amd64 静态二进制**，无需在服务器安装 Go / Node。

```bash
# 在服务器上
cp env.example .env        # 填写 MySQL / JWT_SECRET
chmod +x gongju-admin start.sh
./start.sh                # 访问 http://服务器IP:8080
```

完整步骤、Nginx 反代、systemd 守护、跨平台交叉编译见 **[release/README_部署.md](release/README_部署.md)**。

---

## 功能概览

- **仪表盘**：KPI 概览卡片（工具数 / 用户数 / 待审核等）与统计聚合。
- **资源管理**：工具、分类、接口、管理员、用户的 CRUD。
- **小程序对接**：独立设置页管理小程序 AppSecret、微信凭证、以及**图片审核**（已接百度内容审核，按小程序配置启用）。
- **图片审核**：`POST /api/moderate/image`，归一化返回 合规 / 不合规 / 疑似 / 错误。
- **插件系统**：gRPC 插件宿主，`watermark-remover` 支持多平台无水印解析。

---

## 插件

`watermark-remover` —— 多平台短视频 / 图文无水印解析插件（抖音、TikTok、B 站、小红书），通过 gRPC 与主程序通信，数据存于各自独立的 SQLite 文件。详见 `backend/plugins/`。

---

## 默认账号

| 角色 | 账号 | 密码 |
|---|---|---|
| 超级管理员 | `admin` | `admin123` |

> 首次登录后请务必修改管理员密码，并将 `.env` 中的 `JWT_SECRET` 改为随机长字符串。
