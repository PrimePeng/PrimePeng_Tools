import { defineStore } from 'pinia'
import { ref } from 'vue'
import { login as loginApi, getMe } from '@/api/auth'
import type { Admin } from '@/types'

export const useAuthStore = defineStore('auth', () => {
  const token = ref<string>(localStorage.getItem('token') || '')
  const admin = ref<Admin | null>(null)

  function setToken(t: string) {
    token.value = t
    localStorage.setItem('token', t)
  }

  async function login(username: string, password: string) {
    const res = await loginApi(username, password)
    setToken(res.token)
    admin.value = res.admin
    localStorage.setItem('admin', JSON.stringify(res.admin))
  }

  async function fetchMe() {
    if (!token.value) return
    try {
      admin.value = await getMe()
    } catch {
      logout()
    }
  }

  function logout() {
    token.value = ''
    admin.value = null
    localStorage.removeItem('token')
    localStorage.removeItem('admin')
  }

  return { token, admin, login, fetchMe, logout, setToken }
})
