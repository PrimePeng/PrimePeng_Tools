import { createRouter, createWebHistory } from 'vue-router'
import { useAuthStore } from '@/stores/auth'

// 同步导入：避免全局路由过渡（transition + mode="out-in"）配合懒加载异步组件时，
// 在 chunk 解析期间出现内容区空白/卡顿。本项目体量小，全量打包无碍。
import Login from '@/views/Login.vue'
import AdminLayout from '@/layout/AdminLayout.vue'
import Dashboard from '@/views/Dashboard.vue'
import Categories from '@/views/Categories.vue'
import Tools from '@/views/Tools.vue'
import Apis from '@/views/Apis.vue'
import Users from '@/views/Users.vue'
import Admins from '@/views/Admins.vue'
import Plugins from '@/views/Plugins.vue'
import Settings from '@/views/Settings.vue'
import PluginSettingsPage from '@/views/PluginSettingsPage.vue'

const routes = [
  {
    path: '/login',
    name: 'login',
    component: Login,
    meta: { public: true },
  },
  {
    path: '/',
    component: AdminLayout,
    redirect: '/dashboard',
    children: [
      { path: 'dashboard', name: 'dashboard', component: Dashboard, meta: { title: '仪表盘' } },
      { path: 'categories', name: 'categories', component: Categories, meta: { title: '分类管理' } },
      { path: 'tools', name: 'tools', component: Tools, meta: { title: '工具管理' } },
      { path: 'apis', name: 'apis', component: Apis, meta: { title: '接口管理' } },
      { path: 'users', name: 'users', component: Users, meta: { title: '用户管理' } },
      { path: 'admins', name: 'admins', component: Admins, meta: { title: '管理员' } },
      { path: 'plugins', name: 'plugins', component: Plugins, meta: { title: '插件管理' } },
      { path: 'settings', name: 'settings', component: Settings, meta: { title: '小程序管理' } },
      { path: 'plugins/:name/settings', name: 'plugin-settings', component: PluginSettingsPage, meta: { title: '插件设置' } },
    ],
  },
  { path: '/:pathMatch(.*)*', redirect: '/dashboard' },
]

const router = createRouter({
  history: createWebHistory(),
  routes,
})

router.beforeEach((to) => {
  const auth = useAuthStore()
  if (!to.meta.public && !auth.token) {
    return { path: '/login' }
  }
  if (to.path === '/login' && auth.token) {
    return { path: '/dashboard' }
  }
})

export default router
