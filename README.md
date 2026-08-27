# 万能工具箱 · 管理后台

为「万能工具箱」小程序 / App 配套的管理后台。**后续的工具、分类、接口与用户都由该后台统一管理与下发。**

- **后端**：Go（Gin + GORM + SQLite，JWT 鉴权），零配置即可运行，可一键切换 MySQL。
- **前端**：Vue 3 + TypeScript + Vite，UI 完全复刻 `index.html` 模板的设计语言（主色 `#2B5CFE`、侧边栏嵌套菜单、KPI 卡片、SVG 折线/雷达图、数据表格）。

## 目录结构

```
gongju_serve/
├── index.html            # 原始 UI 模板（设计参考）
├── backend/              # Go 后端
│   ├── main.go
│   ├── config/           # 配置加载（env）
│   └── internal/
│       ├── model/        # 数据模型（Admin/Category/Tool/Api/User）
│       ├── pkg/          # db 初始化 / 统一响应 / JWT
│       ├── middleware/   # 鉴权中间件
│       ├── handler/      # auth / dashboard / 通用 CRUD / admins
│       ├── router/       # 路由注册
│       └── service/      # 种子数据
└── frontend/             # Vue + TS 前端
    └── src/
        ├── api/          # axios 封装 + 资源接口
        ├── components/   # 布局与可复用组件（图表/表格/弹窗…）
        ├── composables/  # useList 列表通用逻辑
        ├── layout/       # AdminLayout（顶栏 + 侧边栏）
        ├── router/       # 路由 + 鉴权守卫
        ├── stores/       # Pinia 鉴权
        ├── views/        # 各页面
        └── styles/       # 设计令牌（与模板一致）
```

## 快速开始

### 1. 启动后端（默认 SQLite，开箱即用）

```bash
cd backend
go run .
# 默认监听 http://localhost:8080
```

- 首次启动自动建表并写入种子数据。
- 默认管理员：`admin` / `admin123`
- 配置见 `backend/.env`（可切换为 MySQL：`DB_DRIVER=mysql` 并填写连接信息）。

### 2. 启动前端

```bash
cd frontend
npm install
npm run dev
# 访问 http://localhost:5173
```

开发期前端通过 Vite 代理把 `/api` 转发到 `http://localhost:8080`，无需处理跨域。

> 生产构建：`npm run build`，产物在 `frontend/dist/`，交由 Nginx / 静态服务器托管，反向代理到后端即可。

## 功能模块

| 模块 | 说明 |
| --- | --- |
| 仪表盘 | KPI、近 6 个月增长趋势、分类分布进度、覆盖雷达、最近新增 |
| 分类管理 | 工具分类的增删改查 |
| 工具管理 | 工具（含所属分类、入口、状态、扩展 JSON 配置）管理 |
| 接口管理 | 工具箱对外/对内 API 的管理（方法、路径、分组、鉴权） |
| 用户管理 | 小程序 / App 端用户的查看、启用/禁用、删除 |
| 管理员 | 后台操作员账号、角色（超级/编辑/只读）、状态管理 |

## 后端 API 约定

- 统一信封：`{ "code": 0, "message": "ok", "data": ... }`，`code !== 0` 表示业务错误。
- 鉴权：`Authorization: Bearer <token>`，除 `POST /api/auth/login` 外均需要。
- 分页列表：`GET /api/{resource}?page=1&pageSize=10&keyword=`，返回 `{ list, total, page, pageSize }`。
- 资源路由：`/api/categories`、`/api/tools`、`/api/apis`、`/api/users`、`/api/admins`（均支持 GET 列表 / POST 新建 / GET :id / PUT :id / DELETE :id）。

## 扩展建议

- 增加「操作日志」「角色权限（RBAC）」可复用现有 `Admin` 模型与中间件。
- 仪表盘数据为实时聚合；后续可接入真实埋点 / 使用量统计替换 `handler/dashboard.go` 中的聚合逻辑。
- 前端新增页面：在 `router/index.ts` 注册路由 + `views/` 下新建页面 + `lib/menu.ts` 添加菜单项即可。
