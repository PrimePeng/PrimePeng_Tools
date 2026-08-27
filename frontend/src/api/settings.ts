import { get, put } from './request'

// 全局设置（key→value 映射），目前用于「系统设置」里的小程序配置。
export function getSettings() {
  return get<Record<string, string>>('/settings')
}

export function saveSettings(data: Record<string, string>) {
  return put('/settings', data)
}
