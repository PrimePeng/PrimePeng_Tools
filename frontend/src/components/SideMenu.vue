<template>
  <div class="menu-block">
    <template v-for="item in items" :key="item.title">
      <!-- 含子菜单的父项 -->
      <div
        v-if="item.children && item.children.length"
        :class="rowClass(item)"
        @click="toggle(item)"
      >
        <span v-if="depth === 0" class="mi-icon"><AppIcon :name="item.icon || 'folder'" :size="20" /></span>
        <span v-else class="dot"></span>
        <span class="label">{{ item.title }}</span>
        <span class="arrow" :class="{ open: openMap[item.title] }">
          <AppIcon name="chevron" :size="14" />
        </span>
      </div>

      <!-- 叶子节点 -->
      <router-link
        v-else
        :to="item.path!"
        :class="rowClass(item)"
        @click="toggle(item)"
      >
        <span v-if="depth === 0" class="mi-icon"><AppIcon :name="item.icon || 'folder'" :size="20" /></span>
        <span v-else class="dot"></span>
        <span class="label">{{ item.title }}</span>
      </router-link>

      <!-- 递归子菜单 -->
      <div
        v-if="item.children && item.children.length && openMap[item.title]"
        class="submenu"
        :class="{ 'third-wrap': depth === 1 }"
      >
        <SideMenu :items="item.children" :depth="depth + 1" />
      </div>
    </template>
  </div>
</template>

<script setup lang="ts">
import { reactive, onMounted, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import type { MenuItem } from '@/lib/menu'
import AppIcon from './AppIcon.vue'

const props = withDefaults(defineProps<{ items: MenuItem[]; depth?: number }>(), {
  depth: 0,
})

const route = useRoute()
const router = useRouter()

const openMap = reactive<Record<string, boolean>>({})

function isActive(item: MenuItem): boolean {
  if (!item.path) return false
  const [base, qs] = item.path.split('?')
  if (route.path !== base) return false
  // 无 query 的“全部”类菜单：仅当路由没有任何过滤参数时才高亮
  if (!qs) {
    return Object.keys(route.query).length === 0
  }
  // 带 query 的菜单（如「待审核 ?status=0」）：路由须包含全部该 query 且值相等
  const itemQuery = new URLSearchParams(qs)
  for (const [k, v] of itemQuery.entries()) {
    if (route.query[k] !== v) return false
  }
  return true
}

function descendantActive(item: MenuItem): boolean {
  if (isActive(item)) return true
  return (item.children || []).some(descendantActive)
}

function toggle(item: MenuItem) {
  const hasChildren = !!(item.children && item.children.length)
  // 仅父项（带 path 时）由这里跳转；叶子交给 router-link，避免重复导航
  if (item.path && hasChildren) router.push(item.path)
  const willOpen = hasChildren ? !openMap[item.title] : false
  // 手风琴：点击当前层任意项时，收起同级其它已展开菜单（含主菜单，叶子点击也生效）
  for (const key of Object.keys(openMap)) {
    if (key !== item.title) openMap[key] = false
  }
  if (hasChildren) openMap[item.title] = willOpen
}

function rowClass(item: MenuItem): string[] {
  const cls: string[] = []
  cls.push(props.depth === 0 ? 'menu-item' : 'sub-item')
  if (props.depth === 2) cls.push('third')
  // 仅叶子节点用整块高亮；父级在有子项激活时改为 semibold（蓝色文字），避免与子项重复整块高亮
  const isLeaf = !item.children || item.children.length === 0
  if (isLeaf && isActive(item)) cls.push('active')
  if (props.depth === 0 && !isActive(item) && descendantActive(item)) {
    cls.push('semibold')
  }
  return cls
}

function initOpen(item: MenuItem) {
  if (item.children && item.children.length) {
    if (descendantActive(item)) openMap[item.title] = true
    item.children.forEach(initOpen)
  }
}

onMounted(() => props.items.forEach(initOpen))
// 路由变化（如点击顶部标签栏切换页面）时，自动展开当前页所在的父级菜单链。
// 每个 SideMenu 实例各自持有该 watcher，会逐级把祖先菜单（如 内容管理 → 工具管理）展开；
// 只展开、不强制收起其它分支，避免与点击时的手风琴行为冲突。
watch(
  () => route.fullPath,
  () => props.items.forEach(initOpen),
)
</script>

<style scoped>
.menu-block {
  display: flex;
  flex-direction: column;
  gap: 2px;
}

.menu-item,
.sub-item {
  display: flex;
  align-items: center;
  gap: 12px;
  height: 38px;
  padding: 0 14px;
  border-radius: 6px;
  cursor: pointer;
  color: var(--text);
  font-size: 14px;
  user-select: none;
  text-decoration: none;
}

.mi-icon {
  width: 20px;
  height: 20px;
  flex: 0 0 20px;
  display: flex;
  align-items: center;
  justify-content: center;
  color: var(--text-2);
}

.menu-item.active {
  background: var(--primary-light);
}
.menu-item.active .mi-icon,
.menu-item.active .label {
  color: var(--primary);
}
.menu-item.semibold .label {
  font-weight: 600;
  color: var(--primary);
}
.menu-item.semibold .mi-icon {
  color: var(--primary);
}

/* 子菜单（二级及以下） */
.submenu {
  display: flex;
  flex-direction: column;
  gap: 2px;
}

/* 三级菜单容器：浅灰底 + 圆角 + 内边距，与一/二级明显区隔（收窄） */
.third-wrap {
  background: var(--bg);
  border-radius: 7px;
  padding: 4px 3px 4px 4px;
  margin: 1px 0;
  border: 1px solid var(--border);
}

.sub-item {
  height: 34px;
  padding-right: 14px;
  font-size: 13px;
  color: var(--text-2);
  gap: 8px;
}
.sub-item .dot {
  width: 4px;
  height: 4px;
  border-radius: 2px;
  background: #9ba6b0;
  flex: 0 0 4px;
  margin-left: 14px;
}
.sub-item.active {
  background: var(--primary-light);
  border-radius: 6px;
}
.sub-item.active .dot {
  background: var(--primary);
}
.sub-item.active .label {
  color: var(--primary);
  font-weight: 600;
}
/* 三级项：圆点改短横线「-」，收窄选中项的横向边距 */
.sub-item.third {
  height: 32px;
  padding-right: 8px;
}
.sub-item.third .dot {
  width: 9px;
  height: 2px;
  border-radius: 1px;
  background: #9ba6b0;
  flex: 0 0 9px;
}
.sub-item.third.active {
  background: var(--primary);
  border-radius: 5px;
}
.sub-item.third.active .label,
.sub-item.third.active .arrow {
  color: #fff;
}
.sub-item.third.active .dot {
  background: #fff;
}

.arrow {
  margin-left: auto;
  color: var(--text-3);
  display: flex;
  transition: transform 0.18s ease;
}
.arrow.open {
  transform: rotate(90deg);
}
.label {
  white-space: nowrap;
}
</style>
