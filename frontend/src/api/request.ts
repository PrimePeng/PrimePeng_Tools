import axios from 'axios'

const instance = axios.create({
  baseURL: '/api',
  timeout: 15000,
})

// 请求拦截：自动附加 JWT。
instance.interceptors.request.use((config) => {
  const token = localStorage.getItem('token')
  if (token) {
    config.headers.Authorization = `Bearer ${token}`
  }
  return config
})

// 响应拦截：解包统一信封 {code,message,data}，未登录跳转登录页。
instance.interceptors.response.use(
  (resp) => {
    const body = resp.data
    if (body && body.code === 0) {
      return body.data
    }
    if (body && body.code === 401) {
      localStorage.removeItem('token')
      if (location.pathname !== '/login') {
        location.href = '/login'
      }
    }
    return Promise.reject(new Error(body?.message || '请求失败'))
  },
  (error) => Promise.reject(error),
)

// 解包后的类型化方法：直接返回 data 部分。
function unwrap<T>(p: Promise<unknown>): Promise<T> {
  return p as unknown as Promise<T>
}

export function get<T>(url: string, params?: Record<string, any>): Promise<T> {
  return unwrap<T>(instance.get(url, { params }))
}
export function post<T>(url: string, data?: any): Promise<T> {
  return unwrap<T>(instance.post(url, data))
}
export function put<T>(url: string, data?: any): Promise<T> {
  return unwrap<T>(instance.put(url, data))
}
export function del<T>(url: string): Promise<T> {
  return unwrap<T>(instance.delete(url))
}

export default instance
