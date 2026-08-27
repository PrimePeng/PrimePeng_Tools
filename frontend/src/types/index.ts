export interface Admin {
  id: number
  username: string
  name: string
  role: string
  status: number
  createdAt: string
}

export interface Category {
  id: number
  name: string
  icon: string
  sort: number
  status: number
  createdAt: string
}

export interface Tool {
  id: number
  name: string
  categoryId: number
  category?: Category
  type: string
  icon: string
  entry: string
  description: string
  config: string
  sort: number
  status: number
  createdAt: string
}

export interface ApiItem {
  id: number
  name: string
  method: string
  path: string
  group: string
  auth: boolean
  description: string
  status: number
  createdAt: string
}

export interface AppUser {
  id: number
  openid: string
  nickname: string
  avatar: string
  phone: string
  status: number
  createdAt: string
}

export interface PageResult<T> {
  list: T[]
  total: number
  page: number
  pageSize: number
}

export interface Kpi {
  label: string
  value: number
  unit: string
  icon?: string // AppIcon 图标名（如 app/tags/api/user/shield）
  accent?: string // 图标/数字主题色（十六进制）
  soft?: string // 图标底色（浅色）
}

export interface Series {
  name: string
  color: string
  data: number[]
}

export interface Trend {
  labels: string[]
  series: Series[]
}

export interface RadarData {
  axes: string[]
  values: number[]
}

export interface DashboardData {
  kpis: Kpi[]
  trend: Trend
  progress: { label: string; value: number }[]
  radar: RadarData
  recent: {
    id: number
    name: string
    type: string
    category: string
    status: number
    time: string
  }[]
}
