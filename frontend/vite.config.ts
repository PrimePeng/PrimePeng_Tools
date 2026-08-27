import { defineConfig } from 'vite'
import vue from '@vitejs/plugin-vue'
import { fileURLToPath, URL } from 'node:url'

export default defineConfig({
  plugins: [vue()],
  resolve: {
    alias: {
      '@': fileURLToPath(new URL('./src', import.meta.url)),
    },
  },
  server: {
    port: 5173,
    proxy: {
      // 开发期把 /api 代理到 Go 后端，避免跨域。
      // 注意：前端「接口管理」页路由为 /apis，与 /api 前缀冲突；
      // 整页刷新时浏览器对 /apis 的 GET 会被代理转发到后端导致 404。
      // 用 bypass 放行 /apis，让它走 Vite 的 history 回退（返回 index.html）。
      '/api': {
        target: 'http://localhost:8080',
        changeOrigin: true,
        bypass(req) {
          const url = req.url || ''
          if (url === '/apis' || url.startsWith('/apis?') || url.startsWith('/apis/')) {
            return url
          }
          return undefined
        },
      },
    },
  },
})
