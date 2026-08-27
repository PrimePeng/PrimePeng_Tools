import { get, post, put, del } from './request'

export interface PluginRoute {
  method: string
  path: string
  summary: string
  public: boolean
}

// SettingField mirrors the backend's plugin manifest settings schema.
// The host renders a standardized settings page from these fields; types:
// text | password | textarea | number | boolean | select.
export interface SettingField {
  key: string
  label: string
  type: string // text | password | textarea | number | boolean | select
  group?: string // section this field is clustered under on the page
  required?: boolean
  secret?: boolean
  help?: string
  placeholder?: string
  default?: string
  options?: string[] // choices for a "select" field
}

export interface PluginInfo {
  name: string
  version: string
  description?: string
  // status: "running" | "disabled" | "missing" | "error"
  status: string
  enabled: boolean
  installed: boolean
  error?: string
  route_count: number
  routes: PluginRoute[]
  // settings schema declared in the plugin's manifest.json (empty if none).
  settings?: SettingField[]
  // settings_page: the plugin ships its OWN settings UI. The host opens it in
  // an iframe instead of rendering the schema form above.
  settings_page?: boolean
  settings_route?: string
  // settings_url: host path serving the plugin's custom settings page
  // (empty when settings_page is false). Opened in an iframe.
  settings_url?: string
}

// 列出所有插件及其状态、路由。
export function listPlugins() {
  return get<PluginInfo[]>('/plugins')
}

// 重新加载指定插件（热替换底层实现，无需重启后端）。
export function reloadPlugin(name: string) {
  return post<{ name: string; status: string }>(`/plugins/${name}/reload`)
}

// 上传并安装插件压缩包（multipart，.zip / .tar.gz，包内含 manifest.json）。
// 插件名称由包内 manifest.json 决定，前端无需（也不应）手填。
export function installPlugin(file: File) {
  const form = new FormData()
  form.append('file', file)
  return post<{ name: string; status: string }>('/plugins/install', form)
}

// 启用已停用/异常的插件。
export function enablePlugin(name: string) {
  return post<{ name: string; status: string }>(`/plugins/${name}/enable`)
}

// 停用插件（保留二进制，路由暂时不可访问）。
export function disablePlugin(name: string) {
  return post<{ name: string; status: string }>(`/plugins/${name}/disable`)
}

// 卸载并删除插件二进制。
export function uninstallPlugin(name: string) {
  return del<{ name: string; status: string }>(`/plugins/${name}`)
}

// 获取插件设置：返回 schema（字段定义）与 values（当前值）。
export function getPluginSettings(name: string) {
  return get<{ schema: SettingField[]; values: Record<string, string> }>(
    `/plugins/${name}/settings`,
  )
}

// 保存插件设置（values 为 { key: value }），保存后宿主会重载插件以应用新环境。
export function savePluginSettings(name: string, values: Record<string, string>) {
  return put<{ name: string }>(`/plugins/${name}/settings`, { values })
}
