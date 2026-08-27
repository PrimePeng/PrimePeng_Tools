# 万能工具箱 · 插件开发标准文档

> 适用范围：基于 HashiCorp go-plugin（gRPC 模式）的后端插件系统。
> 任何新增「需要 API 的功能」都应实现为独立插件，而非直接写进主工程。
> 本文档是开发规范的唯一权威来源，新增插件请严格遵循。

---

## 1. 设计目标与约束

| 目标 | 说明 |
| --- | --- |
| 独立开发 | 每个插件是独立的 `main` 包，可单独 `go build`、单独发布。 |
| 进程隔离 | 插件以**子进程**方式运行，通过 gRPC 与主程序通信；插件崩溃不影响主程序。 |
| 动态生命周期 | 支持上传安装 / 卸载 / 启用 / 停用 / 热重载，无需重启主程序。 |
| 压缩包分发 | 插件以 `.zip` 或 `.tar.gz` 压缩包交付，包内 `manifest.json` 为唯一身份来源。 |
| 身份权威 | 插件名（`name`）**只来自 `manifest.json`**，不手填、不取自文件名。 |

**关键约束（必须遵守）**
- 插件与主程序共享 Go module：`gongju-admin/backend`。插件 `main.go` 必须 `import "gongju-admin/backend/pkg/pluginapi"`。
- 插件是独立进程，**不能**直接访问主程序内存 / 全局变量 / 已打开的 DB 连接。需要数据时通过环境变量 `GONGJU_DB_PATH` 自行打开 SQLite（建议只读）。
- 插件路由**不**经过主程序统一的 `{code,message,data}` 信封，响应由插件完全掌控（见 §7）。

---

## 2. 目录结构

```
backend/
├── pkg/pluginapi/                 # 共享契约（宿主与插件都 import 这个）
│   ├── pluginapi.go               # ToolPlugin 接口、Route/Request/Response、JSON/Text 助手
│   └── pb/                        # protobuf 生成代码（勿手改）
│       ├── pluginapi.proto
│       ├── pluginapi.pb.go
│       └── pluginapi_grpc.pb.go
├── internal/pluginmanager/        # 宿主侧：加载/安装/生命周期/路由挂载
│   ├── manager.go
│   └── archive.go                 # 压缩包解包（zip/tar.gz + 防 zip-slip + chmod）
├── internal/handler/plugins.go    # 管理 API
├── plugins/                       # 插件源码与编译产物
│   ├── example/                   # 参考插件（复制它来起步）
│   │   ├── main.go
│   │   └── manifest.json
│   └── bin/                       # 编译/安装落地的二进制（运行中自动生成）
│       └── example
├── build_plugins.sh               # 本地编译所有插件到 bin/
├── package_plugin.sh              # 把单个插件打成可分发压缩包
└── gen_proto.sh                   # 重新生成 gRPC 代码
```

---

## 3. 开发环境

| 依赖 | 版本 | 用途 |
| --- | --- | --- |
| Go | **1.24** | 主工程 `go.mod` 声明 |
| HashiCorp go-plugin | **v1.8.0** | 插件主机框架（gRPC 模式） |
| google.golang.org/grpc | **v1.69.4** | 传输层 |
| google.golang.org/protobuf | **v1.36.6** | 序列化 |
| protoc | 系统安装（如改 proto） | 生成代码 |
| protoc-gen-go | **v1.36.6** | `go install google.golang.org/protobuf/cmd/protoc-gen-go@v1.36.6` |
| protoc-gen-go-grpc | **v1.5.1** | `go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@v1.5.1` |

> 修改 `pluginapi.proto` 后运行 `./gen_proto.sh`（依赖上述两个 plugin 在 `$HOME/go/bin`，确保它在 `PATH`）。

---

## 4. 共享契约：你必须实现什么

宿主与插件通过 `pkg/pluginapi` 约定交互。插件作者**只接触下面这些类型**，永远不直接碰 protobuf。

### 4.1 `ToolPlugin` 接口（每个插件必须实现）

```go
type ToolPlugin interface {
    Name()    (string, error)              // 唯一、URL 安全的标识，如 "weather"
    Version() (string, error)              // 版本字符串，如 "1.0.0"
    Routes()  ([]Route, error)             // 本插件要挂载的 HTTP 路由
    Handle(req PluginRequest) (*PluginResponse, error) // 处理某个路由的请求
}
```

### 4.2 `Route` —— 声明一个路由

```go
type Route struct {
    Method  string `json:"method"`   // GET / POST / PUT / DELETE / ...（大写）
    Path    string `json:"path"`     // 插件相对路径，必须以 "/" 开头，如 "/ping"
    Summary string `json:"summary"`  // 人类可读描述（展示在管理页）
    Public  bool   `json:"public"`   // true => 不鉴权挂载；false => 需 JWT
}
```

### 4.3 `PluginRequest` —— 宿主转发给你的请求

```go
type PluginRequest struct {
    Method string          // 原始 HTTP 方法
    Path   string          // 宿主侧看到的完整路径
    Route  string          // 你在 Routes() 里声明的路由 pattern（用它做分发）
    Query  map[string][]string
    Header http.Header
    Body   []byte
}
```

### 4.4 `PluginResponse` —— 你返回给宿主的响应

```go
type PluginResponse struct {
    StatusCode int
    Header     http.Header
    Body       []byte
}
```

### 4.5 响应助手（推荐，自动带 Content-Type）

```go
pluginapi.JSON(status int, v interface{}) (*PluginResponse, error) // 自动 json.Marshal
pluginapi.Text(status int, s string) (*PluginResponse, error)      // text/plain
```

### 4.6 握手常量（插件只需在 `plugin.Serve` 里引用）

```go
pluginapi.Handshake // ProtocolVersion=1, MagicCookieKey="GONGJU_PLUGIN_MAGIC", MagicCookieValue="gongju-admin"
```

---

## 5. 一个完整插件骨架（照抄起步）

```go
package main

import (
    "gongju-admin/backend/pkg/pluginapi"
    "github.com/hashicorp/go-plugin"
    "google.golang.org/grpc"
)

type MyPlugin struct{}

func (p *MyPlugin) Name()    (string, error) { return "myplugin", nil }
func (p *MyPlugin) Version() (string, error) { return "1.0.0", nil }

func (p *MyPlugin) Routes() ([]pluginapi.Route, error) {
    return []pluginapi.Route{
        {Method: "GET",  Path: "/ping", Summary: "健康检查", Public: true},
        {Method: "POST", Path: "/hello", Summary: "示例接口"},
    }, nil
}

func (p *MyPlugin) Handle(req pluginapi.PluginRequest) (*pluginapi.PluginResponse, error) {
    switch req.Route {
    case "/ping":
        return pluginapi.JSON(200, map[string]any{"pong": true})
    case "/hello":
        return pluginapi.JSON(200, map[string]any{"hello": string(req.Body)})
    default:
        return pluginapi.JSON(404, map[string]string{"error": "not found", "route": req.Route})
    }
}

func main() {
    plugin.Serve(&plugin.ServeConfig{
        HandshakeConfig: pluginapi.Handshake,
        // 必须设置 GRPCServer，否则 go-plugin 会静默回退到 net/rpc 传输层。
        GRPCServer: func(opts []grpc.ServerOption) *grpc.Server {
            return grpc.NewServer(opts...)
        },
        Plugins: map[string]plugin.Plugin{
            "tool": &pluginapi.ToolPluginGo{Impl: &MyPlugin{}},
        },
    })
}
```

> **不要**改动 `Plugins` 的 key（必须是 `"tool"`）和 `Impl` 字段名。

---

## 6. `manifest.json` 规范

每个插件目录下**必须**有 `manifest.json`，它随压缩包一起分发，是插件身份的权威来源。

```json
{
  "name": "myplugin",
  "version": "1.0.0",
  "bin": "myplugin",
  "description": "一句话描述这个插件的功能"
}
```

| 字段 | 必填 | 说明 |
| --- | --- | --- |
| `name` | 是 | 插件唯一标识。正则 `^[a-z0-9_-]+$`，建议全小写。同时用作：清单键、二进制落盘名、路由前缀。 |
| `version` | 是 | 语义化版本，如 `1.0.0`。 |
| `bin` | 否 | 包内二进制文件名。留空时默认等于 `name`。用于「二进制文件名 ≠ 逻辑名」的场景。 |
| `description` | 否 | 管理页展示用。 |
| `settings` | 否 | 配置项 schema 数组，见 §10.2。声明后管理页会出现「设置」入口（宿主渲染表单）。 |
| `settings` | 否 | 配置项 schema 数组（见 §10.2）。**推荐方式**：宿主据此自动渲染标准化设置表单，插件只读环境变量取值，UI 与后台完全统一。 |
| `settings_page` | 否 | 设为 `true` 表示插件**自带设置页**（自己渲染 HTML UI），宿主用 iframe 加载。⚠️ 该方式 UI 不在宿主设计体系内、与后台风格天然不一致，**非必要不建议使用**；能用 `settings` schema 表达的需求一律用 schema。 |
| `settings_route` | 否 | 随 `settings_page` 使用，插件设置页路由，默认 `/settings`。插件须在 `Routes()`` 里声明该路由。 |

### `settings` 字段结构

```json
{
  "settings": [
    {
      "key": "cookie",
      "label": "登录 Cookie",
      "type": "password",
      "required": true,
      "secret": true,
      "help": "从已登录的网页端复制的完整 Cookie"
    }
  ]
}
```

| 子字段 | 必填 | 说明 |
| --- | --- | --- |
| `key` | 是 | 稳定标识，同时是注入环境变量的后缀（`PLUGIN_SETTING_<KEY大写>`）。 |
| `label` | 是 | 表单中展示的中文/英文标签。 |
| `type` | 否 | 控件类型：`text` / `password` / `textarea` / `number` / `boolean` / `select`，默认 `text`。`password` 与 `secret:true` 在表单中遮码。 |
| `group` | 否 | 分组名。相同 `group` 的字段在设置页被收进同一个区块（带区块标题），便于多字段归类；缺省归入「基础配置」。 |
| `required` | 否 | 保存时校验非空。 |
| `secret` | 否 | 标记为敏感（表单遮码展示，但不做加密存储）。 |
| `help` | 否 | 字段下方的辅助说明。 |
| `placeholder` | 否 | 输入框内的灰色占位提示（与 `default` 区分：`default` 是初始值，`placeholder` 仅是提示）。 |
| `default` | 否 | 未存储任何值时表单的初始值。 |
| `options` | 否 | `type: "select"` 时的候选项数组。 |

---

## 7. 路由与鉴权

- 插件路由统一挂载在宿主前缀下：

  ```
  /api/v1/plugin/<name>/<route.Path>
```

  例如 `myplugin` 的 `GET /ping` → `GET /api/v1/plugin/myplugin/ping`（版本前缀 `v1` 由宿主统一配置，可在 `main.go` 调 `pm.SetAPIVersion("v2")` 调整；传空字符串则去掉版本段）。

- `Route.Public == true` → 挂到**未鉴权**的 `/api` 组（如健康检查、公开查询）。
- `Route.Public == false`（默认）→ 挂到 **JWT 鉴权**组，调用需在 Header 带 `Authorization: Bearer <token>`。
- **响应不套信封**：宿主把 `PluginResponse` 的 `StatusCode / Header / Body` 原样写回，**不**包进 `{code,message,data}`。插件自己决定返回体和状态码。

> ⚠️ **前端调用插件路由的注意点**：前端 `src/api/request.ts` 的响应拦截器会检查 `body.code === 0`，而插件路由返回的是插件自己的 JSON（通常没有 `code` 字段），会被拦截器判为失败。
> 做法二选一：
> 1. 插件接口返回体自带 `{code:0, message, data}` 形状（推荐，和主程序风格统一）；或
> 2. 前端用「不带信封解包」的独立 axios 实例直连 `/api/plugin/...`。

---

## 8. 打包与分发

### 8.1 本地编译（开发期）

```bash
cd backend
./build_plugins.sh          # 编译 plugins/* 到 plugins/bin/<name>
```

`build_plugins.sh` 会跳过含独立 `go.mod` 的目录（那种插件需自行编译）。开发期改完代码直接 `build_plugins.sh` + 调 `POST /api/plugins/<name>/reload` 热重载，**无需重启主程序**。

### 8.2 打可分发压缩包（交付期）

```bash
cd backend
./package_plugin.sh myplugin          # 默认产出 myplugin.tar.gz
./package_plugin.sh myplugin zip      # 或产出 myplugin.zip
```

产物在 `backend/` 根目录，内容（根目录）为：

```
manifest.json     # 名称以此为准
<bin>             # 插件可执行二进制（默认文件名 = name，可被 manifest 的 bin 覆盖）
```

宿主安装流程（`InstallArchive`）：解包 → 读 `manifest.json` 取 `name` → `chmod 0o755` 二进制 → gRPC 握手校验 → 落盘 `plugins/bin/<name>` 并启动；**任一环节失败则清理临时目录并拒绝**。

---

## 9. 安装与生命周期管理 API

所有管理端点都遵循主程序统一信封 `{code,message,data}`，HTTP 恒 `200`，真实状态在 `code`（`0` 成功，`401` 未登录）。

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/api/plugins` | 列出全部插件（名称/版本/状态/是否启用/路由）。状态：`running` / `disabled` / `missing` / `error` |
| POST | `/api/plugins/install` | **安装**：`multipart` 上传压缩包，字段名 `file`，支持 `.zip` / `.tar.gz`。名称取自包内 `manifest.json` |
| POST | `/api/plugins/:name/reload` | 重启单个插件（杀旧进程 + 重新握手，保留启用状态） |
| POST | `/api/plugins/:name/enable` | 启用已停用/异常的插件（启动子进程） |
| POST | `/api/plugins/:name/disable` | 停用插件（杀进程、保留二进制，路由被守卫拦截） |
| DELETE | `/api/plugins/:name` | **卸载**：杀进程 + 删除二进制 + 从清单移除 |

**curl 示例（安装）**

```bash
curl -F "file=@myplugin.tar.gz" http://localhost:8080/api/plugins/install
```

**启用状态持久化**：`plugins/manifest.json` 记录每个插件的 `enabled` 与 `routes`，重启主程序后自动按清单恢复（二进制在且启用的自动启动；不在的标 `missing`）。

---

## 10. 宿主注入的环境变量

| 变量 | 值 | 用途 |
| --- | --- | --- |
| `GONGJU_DB_PATH` | 主程序 SQLite 文件路径 | 插件如需读宿主数据，用此路径自行 `sql.Open`（建议只读，避免与主程序抢写锁） |
| `GONGJU_PLUGIN_DB_PATH` | 宿主为每个插件单独分配的 SQLite 文件路径（`plugins/data/<name>.db`） | 插件**独立存储**入口：插件在自己的进程内打开它并 `AutoMigrate` 自己的模型，从而获得与宿主、与其它插件完全隔离的「独立数据库表」 |

示例（参考 `example` 插件的 `/info`）：

```go
dbPath := os.Getenv("GONGJU_DB_PATH")
pluginDBPath := os.Getenv("GONGJU_PLUGIN_DB_PATH")
```

### 10.1 插件独立存储（独立数据库表）

插件是独立进程，**宿主无法跨进程替插件建表**。因此「独立数据库表」的正确做法是：宿主给每个插件注入**专属数据库文件路径**（上表 `GONGJU_PLUGIN_DB_PATH`），插件在自己进程内打开并迁移自己的模型。

配套助手（来自 `pluginapi`，已处理打开与建表）：

```go
// 打开插件专属库，并对传入的模型执行 AutoMigrate（首次调用即建表）。
// 返回的 *gorm.DB 可保存在包级变量复用。
db, err := pluginapi.OpenPluginDB(&MyModel{} /*, &OtherModel{} */)
```

要点：
- 路径由宿主注入，插件**不要**硬编码数据库位置。
- 模型与迁移都在插件侧完成（宿主不感知插件表结构）。
- 参考实现 `example` 插件已用 `Checkin` 模型演示：GET/POST `/api/v1/plugin/example/checkins` 读写插件专属表，数据落在 `plugins/data/example.db`。

### 10.2 插件设置页（宿主渲染的标准化配置 UI）

当插件需要运营期可配置项（如抖音的登录 Cookie、第三方 API Key），**不要**让用户去改环境变量或重新编译——声明 `settings` schema（见 §6），宿主会自动在「系统管理 → 插件管理 → 设置」打开一个**独立设置页**并托管存储。

> 该设置页是**整页**（非弹窗），由宿主按 schema 统一渲染，风格与后台完全一致；支持字段分组、密码遮码、多行文本、数字、开关、下拉选择等控件。详见 §6 的 `settings[].*` 字段说明。

**数据流：**
1. 插件在 `manifest.json` 的 `settings` 声明字段（如 `douyin_cookie`，可带 `group` 分组、`type` 控件类型、`help` 说明）。
2. 宿主把用户填写的值存进自己的数据库（`plugin_settings` 表，按 `插件名+key` 唯一）。
3. 插件**每次启动/重载时**，宿主把值注入子进程环境：
   - 整体以 JSON 注入 `GONGJU_PLUGIN_SETTINGS`（如 `{"douyin_cookie":"..."}`）；
   - 同时每个字段单独注入 `PLUGIN_SETTING_<KEY大写>`（如 `PLUGIN_SETTING_DOUYIN_COOKIE`）。
4. 插件在代码中读取（见下方「读取配置」）。

**读取配置（推荐二选一）：**

```go
// 方式 A：解析整体 JSON（key 与 manifest 的 settings.key 对应）
var douyinCookie string
if raw := os.Getenv("GONGJU_PLUGIN_SETTINGS"); raw != "" {
    var m map[string]string
    if json.Unmarshal([]byte(raw), &m) == nil {
        douyinCookie = m["cookie"]
    }
}
// 方式 B：直接读按 key 注入的变量（key 转大写）
douyinCookie = os.Getenv("PLUGIN_SETTING_COOKIE")
```

**管理接口（宿主侧）：**
- `GET /api/plugins/:name/settings` → 返回 `{ schema: [...], values: {...} }`（`schema` 来自 manifest，`values` 来自宿主库）。
- `PUT /api/plugins/:name/settings` → body `{ "values": { "cookie": "..." } }`，保存后**自动重载插件**使新环境生效（插件进程会重启并拿到新值）。

**要点：**
- 配置是「宿主拥有、插件只读」——插件进程**不**直接访问 `plugin_settings` 表，只通过环境变量取值。
- 敏感字段（如 `secret: true`）在管理页表单中遮码，但宿主库里按明文存储（本地管理工具，不做加密；如需加密请自行在插件侧处理）。
- 参考实现 `douyin` 插件：`manifest.json` 在 `settings` 里声明抖音/TikTok/B 站三个 Cookie（`type: textarea` + `secret: true` 遮码）+ 代理 + 限流间隔（`type: number`）+ 备注共 6 个字段，并按 `group` 归为「账号凭证 / 网络与限流 / 其他」三组；`main.go` 用 `pluginSettings()` 从 `GONGJU_PLUGIN_SETTINGS` 读取并用于请求头与代理客户端，管理页「设置」填好后解析即生效。证明 schema 方式足以覆盖多平台、多字段、分组的复杂配置。

### 10.3 自定义设置页（插件自渲染 UI，可选 / 不推荐）

> **设计原则**：设置页的 UI 由**宿主统一渲染**，插件只提供配置项的**数据（schema）**。详见 §10.2。
> 宿主那套「schema → 表单」足以覆盖绝大多数需求——包括多组字段、多平台、密码遮码、多行备注。抖音插件就是例子：它在 `settings` 里声明了抖音/TikTok/B 站三个 Cookie + 代理 + 限流 + 备注共 6 个字段，宿主自动渲染出与后台风格一致的标准化表单，无需插件写任何前端。
>
> 只有当配置 UI 需要宿主表单表达不了的能力（如实时图表、拖拽、富文本、跨字段联动校验）时，才考虑本节的 `settings_page`。代价是 UI 脱离宿主设计体系、与后台风格不一致，需插件自行保证美观与可用。

**宿主提供两样东西：**
1. **入口**：插件管理页「设置」按钮 → 跳转独立页面 `/plugins/:name/settings`，页面里用 `<iframe>` 加载 `settings_url`（宿主算好的路径，形如 `/api/v1/plugin/<name>/settings`）。
2. **方法（token 桥）**：宿主在进入设置页时把登录 token 写入同域 cookie `gongju_token`，插件页读取它即可调用宿主设置 API 持久化（`PUT /api/plugins/:name/settings`）。保存后宿主自动重载插件并注入环境变量——与 §10.2 完全一致，插件读取配置的代码一行都不用改。

**插件侧做法：**
- `manifest.json` 增加 `"settings_page": true`，可选 `"settings_route": "/settings"`（缺省即 `/settings`）。
- 在 `Routes()` 里声明该路由（通常 `Public: true`，让 iframe 直接加载）：
  ```go
  {Method: "GET", Path: "/settings", Summary: "插件自定义设置页", Public: true}
  ```
- `Handle` 中对 `/settings` 返回一段**自包含 HTML**（内联 CSS/JS）：页面从 `document.cookie` 读 `gongju_token`，用 `GET /api/plugins/<name>/settings` 取当前值、`PUT` 同样接口写回值（body `{ "values": {...} }`）。HTML 里**不要使用反引号模板字符串**（Go 源码里会破坏 raw string）。

**适用判断：**
- 简单/多字段 key-value（输入框、密码、多行）→ 用 §10.2 的 `settings` schema，宿主自动出标准化表单，零前端代码，风格统一。**首选。**
- 真正需要定制 UI 的特殊场景 → 才用本节的 `settings_page`，并自行保证与后台视觉一致。

---

## 11. 调试与常见坑（必读）

1. **`GRPCServer` 字段缺失 → 静默回退 net/rpc**
   `plugin.Serve` 的 `ServeConfig` 必须设置 `GRPCServer` 函数（见 §5）。漏掉它不会报错，但插件会用旧传输层，握手直接失败。
2. **go-plugin 的 gRPC 适配器里 broker 类型**
   `ToolPluginGo` 的 `GRPCServer` / `GRPCClient` 签名要求 broker 为 `*plugin.GRPCBroker`（已由共享契约处理，插件作者无需关心，但自定义时务必照此）。
3. **可执行权限**
   宿主安装时已强制 `chmod 0o755`。本地用 `build_plugins.sh` 编出的二进制本就带执行位；如果从压缩包分发，宿主会补权限，无需作者手动处理。
4. **`name` 非法**
   `name` 必须匹配 `^[a-z0-9_-]+$`，否则安装被拒（报错「name 非法」）。不要包含大写、中文、空格或斜杠。
5. **`Route.Path` 必须 `/` 开头**
   否则宿主 `normalize` 会自动补 `/`，但最好在 `Routes()` 里就写对。
6. **压缩包内必须有 `manifest.json`**
   缺了会明确报错「压缩包内未找到 manifest.json」；`name` 字段缺失则报「manifest.json 缺少 name 字段」。
7. **压缩包格式**
   仅支持 `.zip`（magic `PK\x03\x04`）和 `.tar.gz`（magic `\x1f\x8b`）。含路径穿越（`../`）的条目会被拒绝（防 zip-slip）。
8. **插件是独立进程**
   不要在 `Handle` 里假设能访问主程序的全局变量 / 配置 / DB 连接。需要配置就走环境变量，需要数据就开 SQLite 只读连接。
9. **`Handle` 里区分路由用 `req.Route`，不是 `req.Path`**
   `req.Route` 是你在 `Routes()` 声明的 pattern（如 `/ping`）；`req.Path` 是宿主的完整路径（如 `/api/plugin/myplugin/ping`）。分发逻辑用 `req.Route`。

---

## 12. 前端集成指引

- **安装/管理**：调 `src/api/plugins.ts` 的 `installPlugin(file)` / `listPlugins()` / `enablePlugin` 等（已在 §9 约定的信封下工作）。
- **调用插件功能接口**：直连 `/api/v1/plugin/<name>/<route>`。注意 §7 的信封说明——要么插件返回 `{code,message,data}`，要么前端用独立 axios 实例。
- **上传组件**：接受 `.zip` / `.tar.gz` / `.tgz`，不要再加「名称输入框」——名称由包内 `manifest.json` 决定。

---

## 13. 标准清单（提交插件前自查）

- [ ] 插件目录 `plugins/<name>/` 下有 `main.go` 和 `manifest.json`。
- [ ] `manifest.json` 的 `name` 满足 `^[a-z0-9_-]+$`，且**与 `Name()` 返回值一致**。
- [ ] `main.go` 正确 `import "gongju-admin/backend/pkg/pluginapi"`，`Plugins` 的 key 为 `"tool"`。
- [ ] `plugin.Serve` 设置了 `GRPCServer` 字段。
- [ ] `Routes()` 中每个 `Path` 以 `/` 开头；公开接口 `Public: true`。
- [ ] `Handle` 用 `req.Route` 做分发，非 `req.Path`。
- [ ] 二进制无需手动 `chmod`（宿主负责）；若本地调试，确认 `go build` 产物可执行。
- [ ] 需要持久数据时只读使用 `GONGJU_DB_PATH`，不反向依赖主程序内存状态。
- [ ] 需要运营期配置（Cookie / API Key 等）时，在 `manifest.json` 声明 `settings`，插件内用 `GONGJU_PLUGIN_SETTINGS` / `PLUGIN_SETTING_<KEY>` 读取；不要在代码里硬编码。
- [ ] 管理页「设置」保存后可正确生效（PUT `/api/plugins/:name/settings` 会触发重载，插件拿到新环境变量）。
- [ ] 用 `./package_plugin.sh <name>` 产出压缩包，并通过 `POST /api/plugins/install` 验证安装成功、路由可访问（默认前缀 `/api/v1/plugin/<name>/...`）。
- [ ] 如插件需要持久化，使用 `pluginapi.OpenPluginDB(&MyModel{})` 在自己的进程内建表（数据落在 `plugins/data/<name>.db`，与宿主主库隔离），不依赖宿主主库。
- [ ] 文档/管理页能看到该插件的 `version` 与 `routes`。

---

## 14. 参考实现

`backend/plugins/example/` 是最小可运行参考：`/ping`（公开）、`/echo`、`/info`（演示 `GONGJU_DB_PATH` 注入）。新增插件请**复制该目录**改名字与逻辑，能避免 90% 的脚手架错误。
