import { ref, watch } from 'vue'
import { useRoute, useRouter, type RouteLocationNormalizedLoaded } from 'vue-router'

export interface TabItem {
  path: string
  title: string
  closable: boolean
}

// 模块级单例：布局组件常驻时标签页不会因路由切换而丢失
const tabs = ref<TabItem[]>([])
const active = ref('')
let seeded = false

function titleOf(route: RouteLocationNormalizedLoaded): string {
  return (route.meta.title as string) || (route.name as string) || '未命名'
}

export function useTabs() {
  const route = useRoute()
  const router = useRouter()

  // 确保当前路由对应的标签存在并设为激活
  function ensure(r: RouteLocationNormalizedLoaded) {
    const path = r.path
    const title = titleOf(r)
    const existing = tabs.value.find((t) => t.path === path)
    if (!existing) {
      tabs.value.push({ path, title, closable: path !== '/dashboard' })
    } else {
      existing.title = title
    }
    active.value = path
  }

  // 关闭标签；若关闭的是激活项，则跳到相邻标签
  function close(path: string) {
    const idx = tabs.value.findIndex((t) => t.path === path)
    if (idx === -1) return
    const t = tabs.value[idx]
    if (!t.closable) return
    tabs.value.splice(idx, 1)
    if (active.value === path) {
      const next = tabs.value[idx] || tabs.value[idx - 1]
      if (next) router.push(next.path)
    }
  }

  function go(path: string) {
    if (path !== active.value) router.push(path)
  }

  // 关闭「其他」标签：保留当前标签与不可关闭的首页
  function closeOthers(path: string) {
    tabs.value = tabs.value.filter((t) => t.path === path || !t.closable)
    if (active.value !== path) router.push(path)
  }

  // 关闭「全部」标签：仅保留不可关闭的首页
  function closeAll() {
    tabs.value = tabs.value.filter((t) => !t.closable)
    const first = tabs.value[0]
    if (first) router.push(first.path)
  }

  // 初始化：注入首页（仪表盘，不可关闭）并同步当前路由
  function seed() {
    if (seeded) return
    seeded = true
    if (!tabs.value.find((t) => t.path === '/dashboard')) {
      tabs.value.push({ path: '/dashboard', title: '仪表盘', closable: false })
    }
    ensure(route)
  }

  return { tabs, active, ensure, close, closeOthers, closeAll, go, seed }
}
