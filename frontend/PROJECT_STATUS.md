# 万能工具箱管理后台 · 前端 PROJECT_STATUS

> 最后更新：2026-08-27
> 状态：**可运行 MVP（标准模版化 + 响应式 + 统一标题栏 已完成）**

## 一、技术栈
| 维度 | 选型 |
|---|---|
| 框架 | Vue 3.4（`<script setup>` 语法） |
| 语言 | TypeScript 5.4 |
| 构建 | Vite 5.2 |
| 路由 | vue-router 4.3（`createWebHistory`，history 模式） |
| 状态 | Pinia 2.1（仅 `auth` store） |
| 请求 | axios 1.7（baseURL `/api`，拦截器自动附 JWT + 解包信封） |

## 二、目录结构
```
frontend/
├── index.html
├── package.json                 # scripts: dev / build / typecheck / preview
├── vite.config.ts               # :5173，/api 代理 → :8080（bypass /apis 避免刷新 404）
├── tsconfig.json
└── src/
    ├── main.ts                  # 挂载 app + router + pinia
    ├── App.vue
    ├── api/
    │   ├── request.ts           # axios 实例 + 拦截器（附 token / 解包 {code,message,data} / 401 跳登录）
    │   ├── auth.ts              # 登录 / 当前管理员
    │   └── resource.ts          # 泛型资源 CRUD 封装 + dashboardStats()
    ├── types/index.ts           # Admin / Category / Tool / ApiItem / AppUser / PageResult / DashboardData
    ├── router/index.ts          # 路由表 + 登录守卫
    ├── stores/auth.ts           # token / 当前管理员 / 登录登出
    ├── lib/menu.ts              # 侧边栏菜单（支持多级嵌套）
    ├── composables/
    │   ├── useList.ts           # 列表页通用：分页 / 搜索 / 状态过滤 / 增删改
    │   └── useTabs.ts           # 标签栏多例单例：打开/关闭/关闭其他/关闭全部
    ├── layout/AdminLayout.vue    # 标准模版壳：AppHeader + SideMenu 一个整体，<router-view> 一个整体
    ├── components/
    │   ├── AppHeader.vue        # 顶栏（品牌 / 标签栏 / 右键菜单 / 退出）
    │   ├── SideMenu.vue         # 多级侧边导航（手风琴 + 标签联动展开）
    │   ├── PageView.vue         # 标准内容容器（统一内边距 + 标题栏 title/subtitle + #actions 插槽）
    │   ├── StatCard.vue         # 标准化 KPI/概览卡片（灰色 plain / 彩色 accent 两态，自适应）
    │   ├── Panel.vue            # 标准化卡片容器（标题行 + 内容插槽）
    │   ├── BaseTable.vue        # 通用表格
    │   ├── BaseModal.vue        # 通用弹窗
    │   ├── Pagination.vue       # 分页
    │   ├── AppIcon.vue          # 图标
    │   ├── StatusTag.vue        # 状态标签
    │   ├── LineChart.vue        # 趋势折线（自适应填充父卡）
    │   ├── RadarChart.vue       # 雷达图
    │   └── ProgressList.vue     # 分类进度条
    ├── styles/
    │   ├── tokens.css           # 设计令牌（主色 #2B5CFE、圆角、灰阶、边框）
    │   └── global.css           # 全局样式 + 响应式断点
    └── views/
        ├── Login.vue            # 登录页（独立布局，不经 AdminLayout）
        ├── Dashboard.vue        # 仪表盘（KPI + 趋势 + 分类分布 + 最近活动）
        ├── Categories.vue       # 分类管理
        ├── Tools.vue            # 工具管理（含 全部工具 / 待审核 快捷筛选）
        ├── Apis.vue             # 接口管理
        ├── Users.vue            # 用户管理
        └── Admins.vue           # 管理员管理
```

## 三、运行 / 构建
```bash
cd frontend
npm install
npm run dev         # 开发服务器 :5173（代理 /api → :8080）
npm run build       # 产出 dist/
npm run typecheck   # vue-tsc --noEmit
npm run preview     # 预览构建产物
```
> 默认管理员：`admin / admin123`（后端 seed 注入）。

## 四、路由与页面
| 路径 | 页面 | 标题 | 备注 |
|---|---|---|---|
| `/login` | Login | — | 公开，不经布局 |
| `/dashboard` | Dashboard | 仪表盘 | 聚合统计 + 4 张图表卡（等高） |
| `/categories` | Categories | 分类管理 | 概览 KPI + 表格 |
| `/tools` | Tools | 工具管理 | 含 `?status=0` 待审核筛选 |
| `/apis` | Apis | 接口管理 | ⚠️ 路径以 `/api` 开头，已被 vite `bypass` 放行，刷新不再 404 |
| `/users` | Users | 用户管理 | |
| `/admins` | Admins | 管理员 | |

路由守卫（`router.beforeEach`）：未登录访问非公开页 → 跳 `/login`；已登录访问 `/login` → 跳 `/dashboard`。未知路径 → 重定向 `/dashboard`。

## 五、标准化模版体系（核心设计）
- **壳（常驻，不重复写）**：`AdminLayout` = `AppHeader`（顶栏+标签栏+右键菜单） + `SideMenu`（侧边）。所有业务页通过路由 `children` 注入，导航/顶栏零重复。
- **内容容器**：每个页面根节点写 `<PageView :title="'X管理'" :subtitle="'共 N 个X'">…</PageView>`，自动获得统一内边距、标题栏（标题左 + 主操作右）。新增页面只需：建 `views/Xxx.vue` + 在 `router/index.ts` 加一条 children。
- **组件标准化**：KPI 卡片统一用 `<StatCard>`；带标题的内容块统一用 `<Panel title="...">`，删除了原先散落在各页的内联 `.ov-card` / `.card`。

## 六、响应式
- KPI 概览行：宽屏 4 列 → `≤1050px` 2 列 → `≤640px` 1 列（4→2→1，不溢出）。
- 首页 KPI 容器：`auto-fit` 优雅减列。
- 图表行：允许换行 + 子项 `min-width:280px`；第一/二行均等高（折线图、进度、雷达均自适应填充父卡，无突兀留白）。

## 七、请求层
- `request.ts`：baseURL `/api`，请求拦截自动加 `Bearer`；响应拦截解包 `{code,message,data}`，`code!==0` 抛错，`code===401` 清 token 跳登录。
- `resource.ts`：`listResource / getResource / createResource / updateResource / deleteResource` 泛型封装，对应后端 REST。

## 八、插件管理页（/plugins）
- 入口：侧边栏「系统管理 → 插件管理」（与标准模版一致，`PageView` + `StatCard` + `Panel` + `BaseTable`）。
- KPI：`StatCard` 展示插件总数 / 已加载 / 异常 / 路由总数。
- 列表列：名称 / 版本 / 状态(`StatusTag`) / 路由数 / 路由明细(方法+路径+公开标记) / 操作(重新加载)。
- `api/plugins.ts`：`listPlugins()` / `reloadPlugin(name)`；重载走 `POST /api/plugins/:name/reload`，无需刷新整页。

## 九、已知限制 / 后续
- [ ] 登录后未做「记住我 / 过期刷新」。
- [ ] 表单校验较弱（仅必填基础校验）。
- [ ] 列表页「搜索框」仍各自写在筛选区，未统一收进 `PageView` 标题栏。
- [ ] 仪表盘图表为静态 SVG 组件，数据来自 `dashboard/stats`，无实时刷新。
- [ ] 生产部署需在静态服务器配置 history 回退（`try_files $uri /index.html`），否则刷新子路由 404。
