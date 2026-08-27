import { get, post, put, del } from './request'
import type { PageResult, DashboardData } from '@/types'

// 通用资源的增删改查封装，对应后端 REST 路由。
export function listResource<T>(
  path: string,
  params: { page?: number; pageSize?: number; keyword?: string } = {},
) {
  return get<PageResult<T>>(`/${path}`, params)
}

export function getResource<T>(path: string, id: number) {
  return get<T>(`/${path}/${id}`)
}

export function createResource<T>(path: string, data: Partial<T>) {
  return post<T>(`/${path}`, data)
}

export function updateResource<T>(path: string, id: number, data: Partial<T>) {
  return put<T>(`/${path}/${id}`, data)
}

export function deleteResource(path: string, id: number) {
  return del(`/${path}/${id}`)
}

export function dashboardStats() {
  return get<DashboardData>('/dashboard/stats')
}
