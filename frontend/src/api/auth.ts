import { post, get } from './request'
import type { Admin } from '@/types'

export function login(username: string, password: string) {
  return post<{ token: string; admin: Admin }>('/auth/login', {
    username,
    password,
  })
}

export function getMe() {
  return get<Admin>('/auth/me')
}
