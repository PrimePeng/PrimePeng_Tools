# 仪表盘统计接口（Dashboard）

> 适用范围：管理后台首页「仪表盘」的聚合统计，含 KPI 卡片、增长趋势、分类分布、最近新增工具。
> 对应后端：`internal/handler/dashboard.go` → `GET /api/dashboard/stats`（需管理员 Bearer token）。

## 1. 接口

`GET /api/dashboard/stats`

响应（统一信封 `{ code, msg, data }`，`code===0` 成功）：

```jsonc
{
  "kpis": [
    {
      "label": "工具总数",
      "value": 5,
      "unit": "个",
      "icon": "app"  // AppIcon 图标名，前端渲染真实线性图标（首页走灰色风格，不返回 accent/soft）
    }
    // 其余 KPI：分类总数(tags)、接口总数(api)、用户总数(user)、管理员(shield)
  ],
  "trend": {
    "labels": ["03", "04", "05", "06", "07", "08"],
    "series": [
      { "name": "新增工具", "color": "#2B5CFE", "data": [0,0,0,0,0,5] },
      { "name": "新增用户", "color": "#FF9933", "data": [0,0,0,0,0,0] }
    ]
  },
  "progress": [ { "label": "分类名", "value": 工具数 } ],
  "radar": { "axes": ["分类名", ...], "values": [工具数, ...] },
  "recent": [
    { "id": 1, "name": "工具名", "type": "...", "category": "分类名", "status": 1, "time": "2026/08/27 17:00:00" }
  ]
}
```

## 2. KPI 图标字段说明

| 字段 | 类型 | 含义 |
|---|---|---|
| `label` | string | 指标名称 |
| `value` | number | 指标数值 |
| `unit` | string | 单位（个/人/…） |
| `icon` | string | `AppIcon` 图标字典中的键名，前端 `StatCard` 据此渲染真实线性图标 |
| `accent` | string | **首页不返回**。主题色（图标描边色、数字色），十六进制；列表页概览等彩色风格场景使用 |
| `soft` | string | **首页不返回**。图标圆形底色（浅色），十六进制；列表页概览等彩色风格场景使用 |

> 首页 KPI 刻意**不返回** `accent`/`soft`：`StatCard` 以「无 accent 即灰色风格（`.plain`）」为契约，灰色卡片底 + 灰色图标容器即首页原始外观；仅 `icon` 用于把圆点替换为真实线性图标。
> 当前 5 个 KPI 的图标映射：工具总数→`app`、分类总数→`tags`、接口总数→`api`、用户总数→`user`、管理员→`shield`。
> 这些键已注册在 `frontend/src/components/AppIcon.vue` 的图标字典中（24×24 线性图标）。

## 3. 前端渲染

- `views/Dashboard.vue` 遍历 `data.kpis`，将 `icon`/`accent`/`soft` 透传给 `components/StatCard.vue`。
- `StatCard`：首页 KPI 因无 `accent`/`soft` 走灰色风格（`.plain`）——保留灰色卡片背景与灰色图标容器，仅把旧圆点替换为真实线性图标；列表页概览等传入 `accent`/`soft` 时则为彩色风格。未传 `icon` 时回退为彩色圆点（旧用法兼容）。

## 4. 备注

- KPI 来源为各表 `COUNT`：Tool / Category / Api / User / Admin。
- 趋势为最近 6 个月按 `created_at` 分月统计新增工具与新增用户。
- 分类分布同时驱动「各分类工具数量」进度条与「分类覆盖雷达」两张图。
