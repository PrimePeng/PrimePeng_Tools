# 万能工具箱管理后台 · 后端 PROJECT_STATUS

> 最后更新：2026-08-27
> 状态：**可运行 MVP（核心 CRUD + 鉴权 + 仪表盘聚合 + 小程序对接登录 已完成）**

## 一、技术栈
| 维度 | 选型 |
|---|---|
| 语言 | Go 1.23+ |
| Web 框架 | Gin 1.10 |
| ORM | GORM 1.25 |
| 数据库 | SQLite（纯 Go 驱动 `glebarez/sqlite`，无 CGO）+ MySQL 驱动预留 |
| 鉴权 | JWT v5（`golang-jwt`）+ bcrypt 密码哈希 |
| 配置 | `godotenv` 读取 `.env` |

## 二、目录结构
```
backend/
├── main.go                      # 入口：加载配置 → 初始化 DB → 播种 → 启动 Gin
├── config/config.go             # 运行配置（端口 / JWT / DB 驱动切换）
├── go.mod
└── internal/
    ├── model/
    │   ├── models.go            # 实体：Admin / Category / Tool / Api / User(+unionid)
    │   ├── settings.go          # Setting（key/value 全局配置，通用 KV）
    │   └── miniprogram.go       # MiniProgram（小程序凭证）+ UserOpenid（用户-openid 关联）
    ├── pkg/
    │   ├── db.go                # GORM 初始化（sqlite|mysql 按配置切换）
    │   ├── jwt.go               # 生成 / 解析 token（Claims: Type/AdminID/UserID/Role）
    │   ├── crypto.go            # AppSecret / 审核配置 AES-GCM 加密/解密（enc: 前缀）
    │   ├── baidu_moderate.go    # 百度内容审核客户端（token 缓存 + 图像审核）
    │   └── response.go          # 统一响应信封 OK/Fail/Page
    ├── middleware/auth.go        # Bearer 鉴权中间件（解析 Claims.Type）
    ├── handler/
    │   ├── crud.go              # 泛型泛型 CRUD[T]（List/Get/Create/Update/Delete）
    │   ├── auth.go              # 登录 / 当前管理员
    │   ├── dashboard.go         # 仪表盘聚合统计
    │   ├── admins.go            # 管理员管理（独立 handler，含密码重哈希）
    │   ├── user.go              # 小程序登录 / 当前用户（按 appid 选凭证；unionid 跨小程序打通）
    │   ├── settings.go          # 通用全局设置读写（GET/PUT /api/settings，secret 掩码+加密）
    │   └── miniprogram.go       # 小程序凭证管理 CRUD（GET/POST/PUT/DELETE /api/miniprograms，AppSecret + 图片审核配置加密+掩码）
    │   ├── moderation.go         # 图片审核接口（POST /api/moderate/image，按小程序配置的百度审核审核图片）
    │   └── (router 注入)         # categories/tools/apis/users 走泛型 CRUD
    ├── router/router.go         # 路由注册 + CORS
    └── service/seed.go          # 首次运行播种：超级管理员 + 演示数据 + env WX 配置写入默认 MiniProgram
```

## 三、运行 / 构建
```bash
cd backend
go run .                  # 开发运行，默认 :8080
go build -o server .      # 编译产出二进制
go vet ./...              # 静态检查
```
首次启动会在项目根生成 `gongju_admin.db`（SQLite），并自动播种：
- 超级管理员：`admin / admin123`（bcrypt 哈希存储）
- 5 个分类 + 5 个工具 + 3 个接口演示数据

## 四、API 清单
基础前缀 `/api`，除登录外全部需 `Authorization: Bearer <token>`。

| 方法 | 路径 | 说明 | 鉴权 |
|---|---|---|---|
| GET | `/health` | 健康检查 | 否 |
| POST | `/auth/login` | 登录，返回 `{token, admin}` | 否 |
| GET | `/auth/me` | 当前管理员信息 | 是 |
| POST | `/login` | **小程序登录**：`appid`(可选)+`code` 选凭证换 `openid` → upsert/打通 User → 返回 `{token, user}`（用户 token） | 否 |
| GET | `/user/me` | 当前小程序用户信息（需用户 token） | 用户 token |
| GET | `/miniprograms` | 小程序列表（AppSecret 只回显 `secretSet` 标志；图片审核只回显 `moderationEnabled`/`moderationProvider`/`moderationConfigSet`） | 是 |
| POST | `/miniprograms` | 新增小程序（AppSecret + 图片审核配置加密存储） | 是 |
| PUT | `/miniprograms/:id` | 编辑小程序（AppSecret / 审核配置仅可填不可见明文） | 是 |
| DELETE | `/miniprograms/:id` | 删除小程序 | 是 |
| POST | `/moderate/image` | **图片审核**：`appid`(可选)+`image`(base64)/`imgUrl` 二选一 → 按小程序配置的审核服务商（当前仅百度）审核 → 返回 `result`(pass/reject/review/error) + 命中项 | 用户/管理员 token |
| GET | `/settings` | 读取通用全局设置（secret 掩码） | 是 |
| PUT | `/settings` | 保存通用全局设置（secret AES-GCM 加密后落库） | 是 |
| GET | `/dashboard/stats` | 仪表盘：KPI（首页走灰色风格，仅返回 `icon` 真实图标字段，不返回 `accent`/`soft` 以免卡片变白底）/ 近 6 月趋势 / 分类分布 / 最近工具（详见 `docs/DASHBOARD_API.md`） | 是 |
| GET/POST | `/categories` | 分类列表 / 新建 | 是 |
| GET/PUT/DELETE | `/categories/:id` | 分类详情 / 更新 / 删除 | 是 |
| GET/POST | `/tools` | 工具列表（支持 `keyword` 搜索 + `status` 过滤 + 预加载 Category）/ 新建 | 是 |
| GET/PUT/DELETE | `/tools/:id` | 工具详情 / 更新 / 删除 | 是 |
| GET/POST | `/apis` | 接口列表 / 新建 | 是 |
| GET/PUT/DELETE | `/apis/:id` | 接口详情 / 更新 / 删除 | 是 |
| GET/POST | `/users` | 用户列表 / 新建 | 是 |
| GET/PUT/DELETE | `/users/:id` | 用户详情 / 更新 / 删除 | 是 |
| GET/POST | `/admins` | 管理员列表 / 新建（默认密码 123456，bcrypt 哈希） | 是 |
| GET/PUT/DELETE | `/admins/:id` | 管理员详情 / 更新（密码非空则重哈希）/ 删除 | 是 |

**通用 CRUD 约定**（`crud.go` 泛型）
- 列表查询参数：`page`（默认 1）、`pageSize`（默认 10，≤100）、`keyword`（LIKE 匹配 `SearchFields`）、`status` 等精确过滤（`Filters` 字段）。
- 列表响应：`{ list, total, page, pageSize }`（经统一信封包装）。

## 五、数据模型
| 实体 | 关键字段 | 备注 |
|---|---|---|
| Admin | username(唯一) / password(不序列化) / name / role(super\|editor\|viewer) / status | 登录账号 |
| Category | name / icon / sort / status | 工具分组 |
| Tool | name / categoryId / type / icon / entry / description / config / sort / status | 工具本体，关联 Category |
| Api | name / method / path / group / auth / description / status | 接口登记 |
| User | openid / unionid / nickname / avatar / phone / status | 小程序/App 端用户（unionid 跨小程序打通同一人） |
| MiniProgram | name / appid(唯一) / app_secret(加密,json隐藏) / is_default / status / moderation_enabled / moderation_provider / moderation_config(加密JSON,json隐藏) | 一个小程序接入凭证；支持多套；图片审核配置随小程序走（provider 留作扩展位，当前仅 `baidu`） |
| UserOpenid | user_id / appid / openid（(user_id,appid) 唯一） | 用户在每个小程序下的 openid 关联 |
| Setting | key(唯一) / value(text) / updatedAt | 通用 key/value 全局配置（小程序凭证现存 MiniProgram 表） |

> 所有实体 `status` 字段**无数据库默认值**，由业务层显式赋值（避免 0 值被覆盖的坑）。

## 六、响应信封（前后端契约）
```json
{ "code": 0, "message": "ok", "data": {} }
```
- `code === 0` 成功；非 0 为业务错误（HTTP 状态码恒为 200，错误靠 `code` 区分）。
- `code === 401` 前端拦截器会清除 token 并跳登录页。

### 前端 UI 约定（删除 / 危险操作确认弹窗）
- **全局统一**：所有删除、卸载等危险操作的确认弹窗统一使用 `frontend/src/components/ConfirmDialog.vue`（基于 `BaseModal` 的全局统一样式，居中布局 + 危险态红徽章 + 红按钮），**禁止直接使用浏览器原生 `confirm()`**。
- 已接入页面：小程序管理（Settings）、工具（Tools）、用户（Users）、管理员（Admins）、接口（Apis）、分类（Categories）、插件卸载（Plugins）。
- 用法：页面内 `confirmOpen`(ref) 控制显隐、`confirmMessage` 承载文案、`askXxx(row)` 打开、`confirmXxx()` 在 `@confirm` 中执行真实删除；`@close` 复位 `confirmOpen`。

## 七、小程序对接登录

后端已具备小程序用户登录闭环（详见 `docs/MINIPROGRAM_LOGIN.md`）。

### 核心能力
- **用户登录**：`POST /api/login` 收 `wx.login` 的 `code`（可选 `appid` 指定小程序）→ 按 `appid`/`is_default` 选 `MiniProgram` 凭证 → 调微信 `jscode2session` 换 `openid`+`unionid` → upsert/打通 `User` → 签发**用户 JWT**（`type=user`）返回 `{token, user}`。
- **当前用户**：`GET /api/user/me`（用户 token）返回当前小程序用户。
- **多小程序凭证管理**：`GET/POST/PUT/DELETE /api/miniprograms`（管理员 token）对小程序接入凭证增删改查；AppSecret 加密存储、列表只回显 `secretSet` 标志。前端「小程序管理」为**独立设置页**（顶部小程序选择条 + 左侧「设置分组区」导航：基础信息/微信凭证/图片审核 + 右侧「配置区」表单），不再使用弹窗。
- **跨小程序打通**：同一微信用户（`unionid` 相同，或 `(appid,openid)` 关联）在不同小程序下被识别为**同一个 User**。

### 关键设计
- **多小程序模型**：凭证统一存 `mini_programs` 表（每套 AppID/AppSecret 一行，`appid` 唯一）；登录时客户端可传 `appid` 显式指定，否则用默认/首个启用小程序；库内无任何小程序时回落环境变量 `WX_APP_ID`/`WX_APP_SECRET`。`seed.go` 首次运行把 env 的 WX 配置写入一条默认 `MiniProgram`。
- **用户身份合并**：`resolveUser` 优先按 `unionid` 命中 `User`；否则按 `(appid,openid)` 在 `user_openids` 表命中；都无则新建 `User` 并写入 `user_openids` 关联——保证同一微信用户跨小程序共享一个账号。
- **AppSecret 安全**：AES-GCM 加密存储（密钥由 `JWTSecret` 经 SHA-256 派生，密文 `enc:` 前缀）；`MiniProgram.AppSecret` 字段 `json:"-"` 绝不序列化；前端「小程序管理」加载时绝不回填明文，保存时仅当用户真正输入新值才提交。
- **双 token 体系**：用户 token 与管理员 token 共用 JWT 与签名密钥，靠 `Claims.Type`（`user`/`admin`）区分，接口按类型拦截（用户接口拒绝管理员 token，反之亦然）。
- **禁用用户**：`User.status != 1` 时登录返回 403。

### 依赖与文件
- `internal/handler/user.go`（登录/当前用户）、`internal/handler/miniprogram.go`（小程序 CRUD + 审核配置读写）、`internal/handler/settings.go`（通用设置读写）、`internal/handler/moderation.go`（图片审核接口）、`internal/pkg/crypto.go`（加密）、`internal/pkg/baidu_moderate.go`（百度审核客户端）、`internal/model/miniprogram.go`（MiniProgram/UserOpenid）、`config/config.go`（`WXAppID`/`WXAppSecret` 仅作回落）。

### 图片审核（微信对图片处理类小程序要求严格）
- **背景**：小程序很多图片处理功能，微信对图片内容审核要求严格，需对图片做内容审核；审核配置挂在「小程序管理」里。
- **配置位置**：每个小程序的「图片审核」开关 + 服务商（当前仅 `baidu`）+ 百度 `API Key`/`Secret Key`/`策略 ID`，在「小程序管理」独立设置页的「图片审核」分组中配置。`Secret Key` 与 AppSecret 同样 AES-GCM 加密存储（`moderation_config` 列，JSON 整体 `enc:`），绝不出口明文；前端仅回显「是否已配置」与 `provider`。
- **审核接口**：`POST /api/moderate/image`，小程序端在图片处理前后调用：传 `appid`（可选，缺省用默认小程序）+ `image`(base64，不含 data-uri 前缀) 或 `imgUrl` → 服务端取该小程序的审核配置 → 调百度 `user_defined` 图像审核 → 归一化返回 `result`：`pass`(合规/conclusionType=1) / `reject`(不合规/2) / `review`(疑似/3) / `error`(审核失败/4) + 命中项 `hits`。
- **扩展位**：`moderation_provider` 是枚举列，后续加 `aliyun`/`tencent` 时只新增对应客户端并在 `moderation.go` 按 provider 分发即可，数据结构与接口不变。
- 详见 `docs/IMAGE_MODERATION.md`。

## 八、插件系统（HashiCorp go-plugin）

将「需要 API 的功能」做成独立插件，可单独开发、单独编译、运行时热加载。

### 技术选型
- 采用 go-plugin 的 **gRPC 模式**（Protobuf 契约 + protoc 代码生成）。
- 契约定义：`pkg/pluginapi/pb/pluginapi.proto` → 生成 `pb/pluginapi.pb.go` + `pb/pluginapi_grpc.pb.go`（service `ToolPlugin`：Name/Version/Routes/Handle）。
- 宿主与插件共用**高层契约包** `pkg/pluginapi`：定义对外友好的 `ToolPlugin` 接口（Name/Version/Routes/Handle）、`Route`/`PluginRequest`(`http.Header`+`map[string][]string`)/`PluginResponse`、`ToolPluginGo`（go-plugin `GRPCPlugin` 适配，内嵌 `NetRPCUnsupportedPlugin` 关闭 net/rpc）、以及 `grpcServer`/`grpcClient` 适配器（在高层类型与生成类型间转换）、`JSON()`/`Text()` 辅助函数。插件作者**不直接接触 protobuf**。
- 各插件是后端模块下独立的 `main` 包（`plugins/<name>/main.go`），可单独 `go build -o ../bin/<name> .`。

### 目录
- `pkg/pluginapi/pb/`：Protobuf 契约与生成代码（`.proto` + 生成 `.go`）。
- `pkg/pluginapi/`：高层共享契约（宿主 + 插件都 import）。
- `plugins/example/`：参考插件（`/ping` 公开、`/echo`、`/info`）。
- `internal/pluginmanager/`：扫描 `plugins/bin`、与 `plugins/manifest.json` 对账、`AllowedProtocols=[grpc]`、Dispense、收集元信息、`MountRoutes` 挂载路由；提供 `List`/`Reload`/`InstallArchive`(上传压缩包)/`Enable`/`Disable`/`Uninstall`/`Shutdown`，并用 manifest 持久化启用状态。
- `internal/pluginmanager/archive.go`：压缩包解包（支持 `.zip` / `.tar.gz`，含 zip-slip 防护与符号链接跳过）、从包内 `manifest.json` 读取 `name`/`bin`/`version`、`copyFile` 落地并强制 `chmod +x`。
- `package_plugin.sh <name> [zip|tgz]`：把 `plugins/<name>` 编译为分发包（含 `manifest.json` + 二进制），默认产出 `backend/<name>.tar.gz`。
- `build_plugins.sh`：一键编译所有插件到 `plugins/bin`。
- `gen_proto.sh`：重新生成 pb 代码（需先 `brew install protobuf` 并 `go install` protoc-gen-go / protoc-gen-go-grpc）。

### 改契约后如何重新生成
```bash
cd backend && ./gen_proto.sh
```
依赖：protobuf（protoc 36）、`protoc-gen-go@v1.36.6`、`protoc-gen-go-grpc@v1.5.1`（二进制在 `$HOME/go/bin`，加入 PATH）。宿主端 `google.golang.org/grpc` 已锁定在 `v1.69.4`（生成代码需要 ≥ v1.67 的 `SupportPackageIsVersion9`/`StaticMethod`）。

### 启动流程（main.go）
1. `pluginmanager.New(dir, dbPath)`；若 `PLUGINS_AUTO_BUILD=true` 先 `BuildAll()`。
2. `LoadAll()` 用 `plugins/manifest.json` 与 `plugins/bin` 目录对账：清单中/目录里发现的二进制默认启用并启动；清单标记为停用的仅保留二进制、不启动（其路由仍注册但被守卫拦截）；清单有记录但二进制缺失的标记为 `missing`。新发现的二进制会自动写入清单，重启后仍保留。
3. `defer pm.Shutdown()` 随主进程退出杀掉插件进程。
4. `router.Setup(pm)` 把插件路由挂载进 Gin。

### 路由挂载
- 插件路由统一挂在 `/api/v1/plugin/<name><route.Path>`（版本前缀 `v1` 由宿主 `Manager.SetAPIVersion` 统一配置，默认 `v1`，传空则去掉版本段）。
- `Route.Public=true` → 挂到未鉴权的 `/api` 组；否则挂到 JWT 鉴权组。
- 处理器**请求时按名字动态查找**当前实现（`Dispatch`），因此 `Reload` 热替换无需重新注册 Gin 路由。
- **插件独立存储**：宿主给每个插件注入专属 SQLite 路径 `GONGJU_PLUGIN_DB_PATH`（落地 `plugins/data/<name>.db`），插件在自身进程内 `pluginapi.OpenPluginDB(&Model{})` 打开并 `AutoMigrate`，从而获得与宿主主库、与其它插件完全隔离的「独立数据库表」（`example` 插件用 `Checkin` 模型演示 GET/POST `/api/v1/plugin/example/checkins`）。
- **插件设置（两种模式）**：
  - **宿主托管表单**：插件在 `manifest.json` 的 `settings` 声明配置 schema（如 `cookie`），宿主渲染「设置」弹窗并把值存进 `plugin_settings` 表；插件启动/重载时宿主注入环境变量 `GONGJU_PLUGIN_SETTINGS`(JSON) 与 `PLUGIN_SETTING_<KEY>`。`douyin` 早期用此机制收纳登录 Cookie。
  - **插件自定义设置页**：`manifest.json` 设 `settings_page:true`（可选 `settings_route`，默认 `/settings`），插件在 `Routes()` 声明该路由（通常 `Public`）并返回自包含 HTML；宿主只提供「入口」（`/plugins/:name/settings` 用 iframe 加载 `settings_url`）与「方法」（进入页面时把登录 token 写入同域 cookie `gongju_token`，插件页据此调用 `PUT /api/plugins/:name/settings` 持久化）。保存后宿主仍自动重载并注入环境变量，插件读配置代码不变。`douyin` 现用此模式（Cookie+代理+限流+备注）。

### 插件生命周期 API（需登录）
| 方法 | 路径 | 说明 |
|---|---|---|
| GET | `/api/plugins` | 列出全部插件（名称/版本/状态/是否启用/路由/settings）。状态：`running`/`disabled`/`missing`/`error` |
| POST | `/api/plugins/install` | **安装**：multipart 上传压缩包（字段 `file`，支持 `.zip`/`.tar.gz`）。宿主解包 → 读 `manifest.json` 取 `name` → `chmod +x` 二进制 → gRPC 握手校验 → 落盘 `plugins/bin/<name>` 并启动 |
| GET | `/api/plugins/:name/settings` | 返回该插件的配置 schema 与当前值 `{schema, values}` |
| PUT | `/api/plugins/:name/settings` | 保存配置 `{values:{key:val}}`，保存后自动重载插件使新环境变量生效 |
| POST | `/api/plugins/:name/enable` | 启用已停用/异常的插件（启动子进程） |
| POST | `/api/plugins/:name/disable` | 停用插件（杀进程、保留二进制，路由被守卫拦截） |
| DELETE | `/api/plugins/:name` | **卸载**：杀进程 + 删除二进制 + 从清单移除 |

> 启用状态持久化在 `plugins/manifest.json`，**重启后端后保留**（停用的插件重启后仍为停用）。

### 插件身份约定（重要）
- 插件**分发包是一个压缩包**（`.zip` 或 `.tar.gz`），根目录包含 `manifest.json`（声明 `name`/`version`/`bin`/`description`）与插件可执行二进制。
- **`manifest.json` 的 `name` 是唯一权威身份**：清单键、二进制落盘名、路由前缀 `/api/v1/plugin/<name>/...` 都以它为准；前端不再手填名称。
  - `bin` 可选，默认等于 `name`；若二进制文件名与逻辑名不同（如 `plugin-example`），设 `"bin": "plugin-example"` 即可，宿主会按 `name` 落盘。
- 解包后宿主对二进制强制 `chmod +x`，避免上传丢失可执行权限；握手失败则清理临时目录、拒绝安装。
- `Dispatch` 在请求时校验「启用且运行中」，因此停用的插件路由返回 502 而非打到死进程。

### 如何新增一个插件
1. 复制 `plugins/example` 为 `plugins/<name>`。
2. 实现 `pluginapi.ToolPlugin`（Name/Version/Routes/Handle）。
3. `main()` 调 `plugin.Serve`，**必须**设置 `GRPCServer` 字段（否则 go-plugin 默认回退 net/rpc）：
   ```go
   plugin.Serve(&plugin.ServeConfig{
       HandshakeConfig: pluginapi.Handshake,
       GRPCServer: func(opts []grpc.ServerOption) *grpc.Server {
           return grpc.NewServer(opts...)
       },
       Plugins: map[string]plugin.Plugin{"tool": &pluginapi.ToolPluginGo{Impl: impl}},
   })
   ```
4. 在插件目录放一份 `manifest.json`（`name`/`version`/`bin`/`description`），如 `plugins/example/manifest.json`。
5. 打包：`./package_plugin.sh <name>`（默认产出 `backend/<name>.tar.gz`，含 `manifest.json` + 二进制）；或 `./package_plugin.sh <name> zip` 产出 `.zip`。
6. 加载方式二选一：
   - **本地构建**：`build_plugins.sh` 编译后重启后端，路由自动出现（已存在的同名插件可 `POST /api/plugins/<name>/reload` 热重载）。
   - **上传安装**：在「插件管理」页点「安装插件」，上传压缩包（或 `curl -F file=@<name>.tar.gz POST /api/plugins/install`）。宿主解包、读 `manifest.json` 取名称、gRPC 握手校验，失败则拒绝并清理。

> 插件如需访问主库，宿主会注入环境变量 `GONGJU_DB_PATH`，插件可据此打开自己的只读连接。

### gRPC 接入坑（已踩）
- go-plugin 的 `GRPCPlugin` 接口里 `GRPCServer`/`GRPCClient` 的 broker 类型是 **`*plugin.GRPCBroker`**（不是 net/rpc 的 `*plugin.MuxBroker`）。签名写错不会编译报错（因为 `plugin.Serve` 只要求 `map[string]Plugin`），但运行时会静默回退 net/rpc → 宿主因 `AllowedProtocols=[grpc]` 报 `unsupported plugin protocol "netrpc"`。
- 光在 `ToolPluginGo` 上实现 `GRPCServer/GRPCClient` 还不够，插件 `ServeConfig` 必须设 `GRPCServer`，否则同样回退 net/rpc。
- 适配器已把 `http.Header` 与 `map[string][]string` 与 protobuf 的 `map<string,StringList>` 互转；`StringList` 是为绕开「map value 不能 repeated」而加的包裹类型。

## 九、已知限制 / 后续
- [x] **小程序对接登录已完成（支持多小程序）**：`POST /api/login`（按 `appid` 选凭证、微信 code 换 token）、`GET /api/user/me`、`GET/POST/PUT/DELETE /api/miniprograms`、`GET/PUT /api/settings`、AppSecret 加密存储、unionid 跨小程序打通同一用户。
- [x] **小程序图片审核配置 + 审核接口已完成（当前仅百度）**：小程序管理页可配置「图片审核」（服务商 `baidu` + API Key/Secret Key/策略 ID，Secret Key 加密存储）；`POST /api/moderate/image` 按小程序配置调百度内容审核，归一化返回 `pass/reject/review/error`。provider 留扩展位，后续可加 aliyun/tencent（详见 `docs/IMAGE_MODERATION.md`）。
- [ ] 管理员角色权限（super/editor/viewer）仅存储，**未做接口级 RBAC 拦截**。
- [ ] 无操作日志、无文件上传、无批量操作接口。
- [ ] 演示数据写死在 `seed.go`，无重置入口。
- [ ] CORS 当前为 `*` 全开，生产需收紧。
- [ ] `DB_DRIVER=mysql` 路径已预留但未实测。
- [ ] **小程序后续**：`session_key` 未落库，手机号授权（解密 `encryptedData+iv`）未做；`/api/tools`、`/api/feedback` 仅在 `seed.go` 登记、未实现/挂载。
