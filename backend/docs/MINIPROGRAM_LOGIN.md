# 万能工具箱 · 小程序对接登录 API 文档

> 适用范围：微信小程序端用户登录、当前用户信息获取，以及管理后台「系统管理 → 小程序管理」中多个小程序的 AppID/AppSecret 配置。
> 本文档是小程序对接相关接口与配置的唯一权威来源。

---

## 1. 设计目标与约束

| 目标 | 说明 |
| --- | --- |
| 小程序登录闭环 | 小程序 `wx.login()` 拿 `code` → 后端按 `appid` 选凭证换 `openid` → 自动建/更新用户 → 签发用户 JWT。 |
| **多小程序支持** | 一套后台可接入**多个**微信小程序，各自独立 AppID/AppSecret；登录时由客户端携带 `appid` 指定使用哪套。 |
| 跨小程序用户打通 | 同一微信用户（unionid 相同，或 `(appid,openid)` 关联）在不同小程序下被识别为**同一个 User**。 |
| 配置可后台管理 | 小程序凭证由管理员在「小程序管理」页增删改，落库即生效，无需重启。 |
| 安全存储 | AppSecret **加密存储**（AES-GCM）、**页面不展示明文**、**列表/接口只回显掩码**。 |
| 与管理员 token 解耦 | 用户 token 与管理员 token 共用同一套 JWT 与签名密钥，靠 `Claims.Type` 区分。 |

**关键约定**
- 用户 token 的 `type=user`，中间件/Handler 解析后按 `Type` 决定是否放行（用户接口拒绝管理员 token，反之亦然）。
- 微信换码走 `https://api.weixin.qq.com/sns/jscode2session`，后端需可访问外网。
- AppSecret 在数据库以 `enc:` 前缀的密文保存；读取时由后端解密，明文绝不出现在任何响应里。

---

## 2. 整体流程（多小程序）

```
小程序 A (appid=wxA)                        后端                              微信开放平台
  │  wx.login() → code                       │                                   │
  │── POST /api/login {appid:wxA, code} ───▶│ 按 appid 选取 MiniProgram(wx A)   │
  │                                          │── jscode2session(appid A,        │
  │                                          │     secret A, code) ───────────▶│
  │                                          │◀──────── openid_A + unionid ─────│
  │                                          │ resolveUser(openid_A,unionid)    │
  │                                          │   → 命中已有 User（同 unionid）    │
  │                                          │ 签发 用户JWT(type=user)          │
  │◀────────── {token, user} ───────────────│                                   │

小程序 B (appid=wxB) 用同一微信号登录 → openid_B 不同，但 unionid 相同
  → resolveUser 仍命中上面的同一个 User（跨小程序打通）
```

---

## 3. 数据模型

### 3.1 User（小程序用户）

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| id | uint | 主键 |
| openid | string | 首次登录小程序下的 openid（主标识） |
| unionid | string | 微信开放平台 unionid；**跨小程序打通同一用户的关键** |
| nickname | string | 昵称（登录时可选上报刷新） |
| avatar | string | 头像 URL |
| phone | string | 手机号（当前未从微信获取，预留） |
| status | int | 1=正常 / 非 1=禁用（禁用时登录返回 403） |

### 3.2 MiniProgram（小程序接入凭证）

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| id | uint | 主键 |
| name | string | 展示名，如「万能工具箱-正式版」 |
| appid | string | 微信 AppID（`uniqueIndex`） |
| app_secret | string | 加密存储 `enc:`…，JSON 序列化忽略（`json:"-"`） |
| is_default | bool | 客户端未传 appid 时使用的默认小程序 |
| status | int | 1=启用 / 0=停用 |
| created_at / updated_at | time | 时间戳 |

### 3.3 UserOpenid（用户-小程序 openid 关联）

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| id | uint | 主键 |
| user_id | uint | 关联 User（`uniqueIndex:uniq_user_app`） |
| appid | string | 小程序 AppID（`uniqueIndex:uniq_user_app`） |
| openid | string | 该小程序下的 openid |
| created_at | time | 时间戳 |

> `(user_id, appid)` 唯一：一个用户在每个小程序下至多一条 openid 记录。

### 3.4 Setting（通用 KV，已不再用于小程序凭证）

通用 key/value 存储表，保留作其它全局配置使用；小程序凭证自多小程序改造后统一存放于 `mini_programs` 表。

---

## 4. 配置来源（优先级）

`resolveMiniProgram(appid)` 解析顺序：

1. **显式 appid**：查询 `mini_programs` 中 `appid` 匹配且 `status=1` 的记录；不存在则返回错误。
2. **默认小程序**：`is_default=true` 且启用的记录。
3. **首个启用**：按 `id` 升序取第一个启用的小程序。
4. **环境变量回落**（仅当库内无任何小程序配置时）：`WX_APP_ID` / `WX_APP_SECRET`。

- 首次启动 `seed.go` 若检测到环境变量 WX 配置，会写入一条 `is_default=true` 的「默认小程序」；之后以「小程序管理」页的增删改为准。
- AppSecret 加密密钥由 `JWTSecret` 经 SHA-256 派生（32 字节），与管理员 token 共用同一信任根，无额外配置。

---

## 5. API 清单

基础前缀 `/api`。错误响应遵循统一信封：`{ "code": <非0>, "message": "...", "data": null }`，HTTP 状态码恒为 200，错误靠 `code` 区分（`code=401` 前端拦截器清 token 跳登录）。

| 方法 | 路径 | 说明 | 鉴权 |
| --- | --- | --- | --- |
| POST | `/api/login` | 小程序登录：用 `appid`+`code` 换用户 token | 否（公开） |
| GET | `/api/user/me` | 当前小程序用户信息 | 用户 token |
| PUT | `/api/user/me` | 更新当前用户昵称 | 用户 token |
| POST | `/api/user/avatar` | 上传当前用户头像（multipart 字段 `avatar`） | 用户 token |
| GET | `/uploads/avatars/:filename` | 公开读取用户头像 | 否（公开） |
| GET | `/api/miniprograms` | 小程序列表（AppSecret 只回显掩码/是否已配置） | 管理员 token |
| POST | `/api/miniprograms` | 新增小程序 | 管理员 token |
| PUT | `/api/miniprograms/:id` | 编辑小程序（AppSecret 仅可填不可见明文） | 管理员 token |
| DELETE | `/api/miniprograms/:id` | 删除小程序 | 管理员 token |
| GET | `/api/settings` | 读取通用全局设置 | 管理员 token |
| PUT | `/api/settings` | 保存通用全局设置 | 管理员 token |

---

## 6. 接口详解

### 6.1 POST /api/login

小程序端登录换 token。支持多小程序：可携带 `appid` 指定使用哪套凭证。

**请求体**
```json
{
  "appid": "wx1234567890abcdef",  // 可选：指定小程序 AppID；缺省用默认/首个启用
  "code": "081abc...",            // 微信 wx.login 返回的登录凭证 code（必填）
  "nickname": "小明",             // 可选，上报则刷新用户昵称
  "avatar": "https://..."         // 可选，上报则刷新头像
}
```

**处理流程**
1. 校验 `code` 非空；按 `appid` 解析目标 `MiniProgram`（见 §4）；无可用小程序 → 500。
2. 解密该小程序 AppSecret，调微信 `jscode2session` 换取 `openid` 与 `unionid`。
3. `resolveUser`：优先按 `unionid` 命中已有 User；否则按 `(appid, openid)` 关联命中；都没有则新建 User 并写入 `UserOpenid` 关联。
4. 用户 `status != 1` → 返回 403（账号禁用）。
5. 签发用户 JWT（`type=user`），返回 `{ token, user }`。

**成功响应（200 / code=0）**
```json
{
  "code": 0,
  "message": "ok",
  "data": {
    "token": "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9...",
    "user": { "id": 1, "openid": "oABC...", "unionid": "oUunion...", "nickname": "小明", "avatar": "", "phone": "", "status": 1 }
  }
}
```

**错误码**
| code | 含义 |
| --- | --- |
| 400 | 缺少 `code` / 参数错误 |
| 500 | 服务端未配置小程序（无任何可用凭证） |
| 401 | 微信登录失败（`errcode`/`errmsg`，如 `40013 invalid appid`） |
| 403 | 账号已被禁用 |

**示例**
```bash
# 指定小程序
curl -X POST http://localhost:8080/api/login \
  -H 'Content-Type: application/json' \
  -d '{"appid":"wx1234567890abcdef","code":"081abc...","nickname":"小明"}'
# 不指定 appid（用默认小程序）
curl -X POST http://localhost:8080/api/login \
  -H 'Content-Type: application/json' \
  -d '{"code":"081abc..."}'
```

---

### 6.2 GET /api/user/me

返回当前登录的小程序用户（需用户 token）。

**请求头**：`Authorization: Bearer <user_token>`

**成功响应（200 / code=0）**
```json
{ "code": 0, "message": "ok", "data": { "id": 1, "openid": "oABC...", "unionid": "oUunion...", "nickname": "小明", "avatar": "", "phone": "", "status": 1 } }
```

**错误码**
| code | 含义 |
| --- | --- |
| 401 | 未登录 / token 过期 / token 非法 |
| 403 | token 类型非 `user`（管理员 token 被拒） |
| 404 | 用户不存在 |

---

### 6.3 PUT /api/user/me

更新当前用户昵称，需用户 token。昵称会去除首尾空白，不能为空，且最多 128 个字符。

**请求头**：`Authorization: Bearer <user_token>`

**请求体**
```json
{ "nickname": "新昵称" }
```

**成功响应（200 / code=0）**
```json
{ "code": 0, "message": "ok", "data": { "id": 1, "openid": "oABC...", "unionid": "oUunion...", "nickname": "新昵称", "avatar": "", "phone": "", "status": 1 } }
```

**错误码**
| code | 含义 |
| --- | --- |
| 400 | 请求体格式错误 / 昵称为空 / 昵称超过 128 个字符 |
| 401 | 未登录 / token 过期 / token 非法 |
| 403 | token 类型非 `user` |
| 404 | 用户不存在 |
| 500 | 昵称更新失败 |

**示例**
```bash
curl -X PUT http://localhost:8080/api/user/me \
  -H 'Authorization: Bearer <user_token>' \
  -H 'Content-Type: application/json' \
  -d '{"nickname":"新昵称"}'
```

---

### 6.4 POST /api/user/avatar

上传并更新当前用户头像，需用户 token。请求必须使用 `multipart/form-data`，文件字段名固定为 `avatar`。

**上传限制**
- 仅支持内容实际为 JPEG 或 PNG 的图片，不仅按文件扩展名判断。
- 文件最大 2MB；超限或格式不支持均返回 400。
- 文件保存在服务端 `UPLOAD_DIR/avatars/` 下，生成随机文件名。
- 成功后 `data.avatar` 返回公开读取路径，例如 `/uploads/avatars/0123456789abcdef0123456789abcdef.jpg`；客户端使用独立 API 域名时，应拼接服务端 origin 得到完整 URL。
- 用户再次上传本地头像后，服务端会删除该用户上一张位于 `UPLOAD_DIR` 内的头像文件。

**请求头**：`Authorization: Bearer <user_token>`

**成功响应（200 / code=0）**
```json
{ "code": 0, "message": "ok", "data": { "id": 1, "openid": "oABC...", "unionid": "oUunion...", "nickname": "新昵称", "avatar": "/uploads/avatars/0123456789abcdef0123456789abcdef.jpg", "phone": "", "status": 1 } }
```

**错误码**
| code | 含义 |
| --- | --- |
| 400 | 未选择文件 / 文件超过 2MB / 文件不是 JPEG 或 PNG / 文件读取失败 |
| 401 | 未登录 / token 过期 / token 非法 |
| 403 | token 类型非 `user` |
| 404 | 用户不存在 |
| 500 | 头像保存或用户资料更新失败 |

**示例**
```bash
curl -X POST http://localhost:8080/api/user/avatar \
  -H 'Authorization: Bearer <user_token>' \
  -F 'avatar=@/path/to/avatar.png'
```

---

### 6.5 GET /uploads/avatars/:filename

公开读取已上传的用户头像，无需 token。只接受服务端生成的单层 `.jpg` 或 `.png` 文件名；路径穿越、其他扩展名或不存在的文件返回 404。

该路由不在 `/api` 前缀下。部署在 `https://example.com` 时，用户资料中的 `/uploads/avatars/<filename>` 对应完整地址为：

```text
https://example.com/uploads/avatars/<filename>
```

**示例**
```bash
curl http://localhost:8080/uploads/avatars/0123456789abcdef0123456789abcdef.jpg \
  --output avatar.jpg
```

---

### 6.6 GET /api/miniprograms

小程序列表。**AppSecret 绝不返回**；`secretSet` 指示是否已配置。

**请求头**：`Authorization: Bearer <admin_token>`

**成功响应（200 / code=0）**
```json
{
  "code": 0, "message": "ok",
  "data": [
    { "id": 1, "name": "默认小程序", "appid": "wxA", "isDefault": true,  "status": 1, "secretSet": true },
    { "id": 2, "name": "渠道版",     "appid": "wxB", "isDefault": false, "status": 1, "secretSet": false }
  ]
}
```

---

### 6.7 POST /api/miniprograms

新增一个小程序。AppSecret 在服务端加密后落库。

**请求体**
```json
{
  "name": "渠道版",
  "appid": "wxB",
  "app_secret": "真实的AppSecret",   // 必填
  "isDefault": false,
  "status": 1
}
```

**成功响应**：`{ "code": 0, "data": { "id": 2 } }`

**错误码**：400（缺 AppID / AppID 重复）、500（加密失败）。

---

### 6.8 PUT /api/miniprograms/:id

编辑小程序。`app_secret` 仅在传入**非掩码的新值**时更新；留空或不传则保留原值。设为默认时会清除其它默认标记。

**请求体**（均可选）
```json
{
  "name": "渠道版-改名",
  "app_secret": "新的AppSecret",   // 仅修改时传；不改则省略
  "isDefault": true,
  "status": 1
}
```

**成功响应**：`{ "code": 0, "data": { "ok": true } }`

**错误码**：400（AppID 重复）、404（不存在）、500（加密失败）。

---

### 6.9 DELETE /api/miniprograms/:id

删除小程序配置。成功：`{ "code": 0, "data": { "ok": true } }`；404 不存在。

---

## 7. JWT 说明

用户 token 与管理员 token 共用签名密钥（`JWTSecret`，HS256）。`Claims`：

| 字段 | 用户 token | 管理员 token |
| --- | --- | --- |
| `type` | `user` | `admin` |
| `user_id` | 用户 ID | 空（omitempty） |
| `admin_id` | 空（omitempty） | 管理员 ID |
| `role` | 空 | super/editor/viewer |
| `exp` / `iat` | 72h 有效期 | 72h 有效期 |

签发函数：`pkg.GenUserToken(userID)`（用户）、`pkg.GenToken(adminID, role)`（管理员）。

---

## 8. 安全要点

- **AppSecret 加密存储**：AES-GCM，密钥由 `JWTSecret` 经 SHA-256 派生；无前缀的 legacy 明文值可兼容解密。
- **页面不可见明文**：前端「小程序管理」加载时绝不回填明文，`secretSet` 仅作提示；保存时仅当用户真正输入新值才提交。
- **列表/接口只回显掩码/标志**：`GET /api/miniprograms` 的 `app_secret` 字段被 `json:"-"` 排除，仅返回 `secretSet` 布尔。
- **解耦**：用户 token（`type=user`）与管理员 token（`type=admin`）互不可用的接口，避免越权。

---

## 9. 已知限制 / 后续

- [x] 多小程序 / 多套 AppID：已支持（独立 `mini_programs` 表 + 登录按 `appid` 选凭证 + unionid 跨小程序打通）。
- [ ] `session_key` 仅用于换 `openid`，**未落库**；如需小程序**手机号授权**，需缓存 `session_key` 并解密 `encryptedData+iv`（建议引入 Redis）。
- [ ] 种子接口 `/api/tools`（公开拉工具列表）、`/api/feedback`（反馈上报）仍仅在 `seed.go` 登记，**未实现/未挂载**，小程序要拉工具数据需补。
- [ ] `is_default` 由后端在更新时强制唯一，但无数据库层唯一约束；并发设置默认理论上存在竞态（极低频操作，可接受）。
