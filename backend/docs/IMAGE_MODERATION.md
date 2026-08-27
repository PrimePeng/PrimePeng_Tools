# 图片审核（小程序图片内容审核）

> 适用范围：微信对图片处理类小程序审核要求严格，需在图片处理前后对图片做内容审核。本功能把「图片审核配置」挂在「小程序管理」中（每个小程序独立配置服务商与密钥），并提供 `POST /api/moderate/image` 供小程序端调用。当前仅接入**百度内容审核**，后续可在 `moderation_provider` 扩展位上增加 aliyun/tencent 等，接口与数据结构不变。

---

## 1. 设计目标

- 在小程序配置里新增「图片审核」开关与百度审核凭证，Secret Key 与 AppSecret 同样加密存储、绝不出口明文。
- 提供统一的图片审核接口：小程序端在图片处理前/后调用，按所配置服务商审核，服务端归一化返回「通过/不通过/疑似/异常」。
- 预留扩展位：当前只实现 `baidu`，新增服务商时不破坏现有接口契约。

## 2. 整体流程

```
小程序端 ──POST /api/moderate/image {appid?, image|imgUrl}──▶ 后端
                                                          │
                                  按 appid/默认 解析 MiniProgram
                                                          │
                                    校验 moderation_enabled=1 且 provider=baidu
                                                          │
                              解密 moderation_config → {api_key, secret_key, strategy_id}
                                                          │
                              取百度 access_token（带缓存）→ 调 img_censor/user_defined
                                                          │
                                  归一化 conclusionType → result
                                                          ▼
                          返回 {result, conclusion, conclusionType, hits}
```

- `result`：`pass`(合规/1) / `reject`(不合规/2) / `review`(疑似/3) / `error`(审核失败/4)。
- 小程序端据 `result` 决定是否放行图片处理/展示。

## 3. 数据模型（MiniProgram 新增字段）

| 字段 | 类型 | 说明 |
|---|---|---|
| `moderation_enabled` | int | 1 开启图片审核，0 关闭 |
| `moderation_provider` | string | 审核服务商；当前仅 `baidu`（扩展位） |
| `moderation_config` | text(加密) | JSON 整体 AES-GCM 加密（`enc:` 前缀），结构：`{"api_key":"...","secret_key":"...","strategy_id":0}`；`json:"-"` 绝不序列化出口 |

> `moderation_config` 的 `secret_key` 与 AppSecret 共用同一派生密钥（JWTSecret → SHA-256）加密。前端仅回显 `moderationConfigSet`（是否已配置）与 `moderationProvider`，不回显明文。

## 4. 配置来源与写入

- 配置入口：后台「小程序管理」→ 编辑/新增小程序 → 「图片审核」段落（开关 + 服务商 + API Key/Secret Key/策略 ID）。
- 掩码语义（同 AppSecret）：保存时 `secret_key` 留空或传入 `********` 表示保留已有；`api_key` 留空则保留已有；`strategy_id` 为 0 表示沿用已有/默认策略。
- 校验：开启审核后，若最终合并结果缺少 `api_key` 或 `secret_key`，保存返回 400「百度审核需配置 API Key 与 Secret Key」。

## 5. API 清单

| 方法 | 路径 | 说明 | 鉴权 |
|---|---|---|---|
| POST | `/api/moderate/image` | 图片审核 | 用户/管理员 token |
| GET | `/api/miniprograms` | 列表（含 `moderationEnabled`/`moderationProvider`/`moderationConfigSet`） | 是 |
| POST | `/api/miniprograms` | 新增（可带 `moderationEnabled`/`moderationProvider`/`moderationConfig`） | 是 |
| PUT | `/api/miniprograms/:id` | 编辑（同上，配置部分可增量更新） | 是 |

### 5.1 POST /api/moderate/image

请求体：

```json
{
  "appid": "wx1234567890abcdef",   // 可选：指定小程序；缺省用默认/首个启用
  "image": "<base64，不含 data:image/...;base64, 前缀>",  // 与 imgUrl 二选一
  "imgUrl": "https://example.com/a.jpg"                  // 与 image 二选一
}
```

成功响应：

```json
{
  "code": 0,
  "message": "ok",
  "data": {
    "result": "pass",            // pass | reject | review | error
    "conclusion": "合规",         // 百度原文：合规/不合规/疑似/审核失败
    "conclusionType": 1,          // 1 合规 2 不合规 3 疑似 4 审核失败
    "hits": [                    // 命中项（不合规/疑似时非空）
      { "type": "1", "msg": "色情", "probability": 0.99, "datasetName": "..." }
    ]
  }
}
```

错误码：

| code | 含义 |
|---|---|
| 400 | 参数错误 / image 与 imgUrl 均缺失 / 未找到小程序 / 该小程序未开启图片审核 / 不支持的审核服务商 |
| 500 | 图片审核配置不完整（Secret Key 缺失等） |
| 502 | 获取百度 token 失败 / 百度审核调用失败 |

示例 curl：

```bash
# 用管理员 token 测试（需该小程序已开启百度审核）
curl -X POST http://localhost:8080/api/moderate/image \
  -H 'Authorization: Bearer <ADMIN_TOKEN>' \
  -H 'Content-Type: application/json' \
  -d '{"appid":"wx1234567890abcdef","imgUrl":"https://example.com/a.jpg"}'
```

### 5.2 百度审核接入要点（参考）

- 鉴权：`https://aip.baidubce.com/oauth/2.0/token?grant_type=client_credentials&client_id=<API Key>&client_secret=<Secret Key>` → 返回 `access_token`（有效期约 30 天，服务端已做内存缓存，提前 5 分钟过期重取）。
- 审核：`POST https://aip.baidubce.com/rest/2.0/solution/v1/img_censor/v2/user_defined?access_token=<token>`，`Content-Type: application/x-www-form-urlencoded`，body 含 `image`(base64) 或 `imgUrl`。
- 文档：<https://cloud.baidu.com/doc/ANTIPORN/s/jk42xep4e>
- 支持格式：PNG/JPG/JPEG/BMP/GIF(首帧)/Webp/TIFF/ICO/HEIC/SVG；base64 后 ≤10MB，最短边 128–4096px。

## 6. 安全要点

- `moderation_config` 的 `secret_key` 经 AES-GCM 加密（`enc:` 前缀），与服务端 JWT 密钥同源派生，落库不泄露明文。
- 接口仅做内容审核转发，不持久化用户图片；返回中不含百度原始 `log_id` 之外的敏感字段（仅 `conclusion`/`conclusionType`/`hits`）。
- 审核接口需合法 token；未开启审核或 provider 不匹配时明确报错，不会静默放行。

## 7. 已知限制

- [x] 当前仅实现 `baidu` 一家审核服务商；`moderation_provider` 已留扩展位，新增 aliyun/tencent 时只需在 `internal/pkg` 增加对应客户端、在 `moderation.go` 按 provider 分发。
- [ ] 审核结果目前仅即时返回给调用方，未做异步队列、未落库留痕（如需「已审核记录」审计，后续可加审核日志表）。
- [ ] 前端「测试审核」按钮使用示例图片验证配置连通性，未覆盖真实业务图片的多格式/大图边界。
