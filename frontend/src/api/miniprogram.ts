import { get, post, put, del } from './request'

export interface MiniProgram {
  id: number
  name: string
  appid: string
  isDefault: boolean
  status: number
  secretSet: boolean
  // 图片审核配置（仅当前支持百度）
  moderationEnabled: boolean
  moderationProvider: string
  moderationConfigSet: boolean
}

// 百度图片审核配置（写入时 secret_key 留空表示保留已有）
export interface ModerationConfig {
  api_key?: string
  secret_key?: string
  strategy_id?: number
}

// 新增/编辑共用负载（字段均可选，由调用方决定是否传 app_secret / moderationConfig）。
export interface MpPayload {
  name?: string
  appid?: string
  app_secret?: string
  isDefault?: boolean
  status?: number
  // 图片审核
  moderationEnabled?: number
  moderationProvider?: string
  moderationConfig?: ModerationConfig
}

// 小程序接入凭证管理（多小程序支持）。
export function listMiniPrograms() {
  return get<MiniProgram[]>('/miniprograms')
}

export function createMiniProgram(data: MpPayload) {
  return post<{ id: number }>('/miniprograms', data)
}

export function updateMiniProgram(id: number, data: MpPayload) {
  return put<{ ok: boolean }>(`/miniprograms/${id}`, data)
}

export function deleteMiniProgram(id: number) {
  return del<{ ok: boolean }>(`/miniprograms/${id}`)
}

// 图片审核：小程序图片处理前后调用，按所配置服务商（当前仅百度）审核。
export interface ModerateImageResp {
  result: 'pass' | 'reject' | 'review' | 'error'
  conclusion: string
  conclusionType: number
  hits: { type: string; msg: string; probability: number; datasetName: string }[]
}

export function moderateImage(data: { appid?: string; image?: string; imgUrl?: string }) {
  return post<ModerateImageResp>('/moderate/image', data)
}
