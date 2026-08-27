<template>
  <header class="header">
    <div class="brand">
      <span class="logo"><span class="ring"></span><span class="dot"></span></span>
      <span class="title">万能工具箱 · 管理后台</span>
    </div>

    <nav class="tabs">
      <div
        v-for="t in tabs"
        :key="t.path"
        class="tab"
        :class="{ active: t.path === active }"
        @click="go(t.path)"
        @contextmenu.prevent="onCtx(t, $event)"
      >
        <span class="tab-label">{{ t.title }}</span>
        <span
          v-if="t.closable"
          class="tab-close"
          title="关闭"
          @click.stop="close(t.path)"
          >×</span
        >
      </div>
    </nav>

    <div class="nav-right">
      <span class="ic" title="搜索"><AppIcon name="search" :size="18" /></span>
      <span class="ic" title="刷新" :class="{ spinning: refreshing }" @click="refresh"><AppIcon name="refresh" :size="18" /></span>
      <span class="ic" title="通知"><AppIcon name="bell" :size="18" /></span>
      <span class="ic" title="设置"><AppIcon name="settings" :size="18" /></span>
      <span class="ic" title="全屏" @click="toggleFullscreen"><AppIcon name="fullscreen" :size="18" /></span>
      <span class="divider"></span>
      <span class="admin">
        <span class="avatar">{{ adminInitial }}</span>
        <span class="admin-name">{{ adminName }}</span>
      </span>
      <span class="ic" title="退出登录" @click="onLogout"><AppIcon name="logout" :size="18" /></span>
    </div>

    <!-- 标签右键菜单 -->
    <div
      v-if="ctx.open"
      class="tab-ctx-mask"
      @click="closeCtx"
      @contextmenu.prevent="closeCtx"
    ></div>
    <div
      v-if="ctx.open"
      class="tab-ctx-menu"
      :style="{ left: ctx.x + 'px', top: ctx.y + 'px' }"
    >
      <div class="tab-ctx-item" :class="{ disabled: !ctxClosable }" @click="ctxCloseCurrent">关闭当前标签</div>
      <div class="tab-ctx-item" @click="ctxCloseOthers">关闭其他标签</div>
      <div class="tab-ctx-item" @click="ctxCloseAll">关闭全部标签</div>
    </div>
  </header>
</template>

<script setup lang="ts">
import { computed, onMounted, watch, reactive, inject, ref, type Ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import AppIcon from '@/components/AppIcon.vue'
import { useAuthStore } from '@/stores/auth'
import { useTabs, type TabItem } from '@/composables/useTabs'

const route = useRoute()
const router = useRouter()
const auth = useAuthStore()
const { tabs, active, ensure, close, closeOthers, closeAll, go, seed } = useTabs()

// 顶部栏「刷新」：仅重新挂载当前页面（重拉数据），不整页 reload，避免标签栏丢失。
const triggerRefresh = inject<() => void>('triggerRefresh', () => {})
// 刷新进行中标记：用于让刷新图标旋转，给出明确反馈。
const refreshing = inject<Ref<boolean>>('refreshing', ref(false))

const adminName = computed(() => auth.admin?.name || auth.admin?.username || '管理员')
const adminInitial = computed(() => (auth.admin?.name || auth.admin?.username || 'A').charAt(0))

onMounted(() => seed())
watch(
  () => route.path,
  () => ensure(route),
)

function refresh() {
  triggerRefresh()
}

function toggleFullscreen() {
  if (!document.fullscreenElement) {
    document.documentElement.requestFullscreen?.()
  } else {
    document.exitFullscreen?.()
  }
}

function onLogout() {
  auth.logout()
  router.push('/login')
}

// 标签右键菜单状态与操作
const ctx = reactive({ open: false, x: 0, y: 0, path: '' })

function onCtx(tab: TabItem, e: MouseEvent) {
  ctx.open = true
  ctx.path = tab.path
  // 避免菜单超出视口右/下边界
  const mw = 160
  const mh = 120
  ctx.x = Math.min(e.clientX, window.innerWidth - mw - 8)
  ctx.y = Math.min(e.clientY, window.innerHeight - mh - 8)
}
function closeCtx() {
  ctx.open = false
}
// 当前右键标签是否可关闭：首页（仪表盘）不可关闭，菜单项置灰
const ctxClosable = computed(() => !!tabs.value.find((t) => t.path === ctx.path)?.closable)
function ctxCloseCurrent() {
  if (!ctxClosable.value) {
    closeCtx()
    return
  }
  close(ctx.path)
  closeCtx()
}
function ctxCloseOthers() {
  closeOthers(ctx.path)
  closeCtx()
}
function ctxCloseAll() {
  closeAll()
  closeCtx()
}
</script>

<style scoped>
.header {
  height: 56px;
  flex: 0 0 56px;
  background: var(--primary);
  display: flex;
  align-items: center;
  gap: 12px;
  padding: 0 20px;
  color: #fff;
}
.brand {
  display: flex;
  align-items: center;
  gap: 10px;
}
.brand .logo {
  width: 28px;
  height: 28px;
  position: relative;
  flex: 0 0 28px;
}
.brand .logo .ring {
  position: absolute;
  inset: 3px;
  border: 1.5px solid #fff;
  border-radius: 50%;
}
.brand .logo .dot {
  position: absolute;
  left: 11px;
  top: 11px;
  width: 6px;
  height: 6px;
  background: #fff;
  border-radius: 50%;
}
.brand .title {
  font-size: 16px;
  font-weight: 600;
  white-space: nowrap;
}
/* 原模板同款标签栏：logo 右侧一排已打开页面的 pill 标签 */
.tabs {
  display: flex;
  align-items: center;
  gap: 10px;
  margin-left: 28px;
  flex: 1;
  min-width: 0;
  overflow-x: auto;
  scrollbar-width: none;
}
.tabs::-webkit-scrollbar {
  display: none;
}
.tab {
  flex: 0 0 auto;
  height: 30px;
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 0 12px;
  border-radius: 6px;
  font-size: 13px;
  color: #fff;
  background: var(--primary-dark);
  cursor: pointer;
  white-space: nowrap;
  user-select: none;
  transition: background 0.15s ease;
}
.tab:hover {
  background: var(--primary-dark);
  filter: brightness(1.12);
}
.tab.active {
  background: #fff;
  color: var(--primary);
  font-weight: 600;
}
.tab-label {
  line-height: 1;
}
.tab-close {
  font-size: 15px;
  line-height: 1;
  opacity: 0.7;
  border-radius: 50%;
  width: 16px;
  height: 16px;
  display: flex;
  align-items: center;
  justify-content: center;
}
.tab-close:hover {
  opacity: 1;
  background: rgba(0, 0, 0, 0.08);
}
.tab.active .tab-close:hover {
  background: var(--primary-light);
}

/* 标签右键菜单 */
.tab-ctx-mask {
  position: fixed;
  inset: 0;
  z-index: 200;
}
.tab-ctx-menu {
  position: fixed;
  z-index: 201;
  min-width: 150px;
  background: #fff;
  border-radius: 8px;
  box-shadow: 0 6px 24px rgba(0, 0, 0, 0.16);
  padding: 6px;
  border: 1px solid var(--border-2);
  color: var(--text);
}
.tab-ctx-item {
  padding: 8px 12px;
  font-size: 13px;
  border-radius: 6px;
  cursor: pointer;
  white-space: nowrap;
}
.tab-ctx-item:hover {
  background: var(--primary-light);
  color: var(--primary);
}
.tab-ctx-item.disabled {
  color: var(--text-3);
  opacity: 0.55;
  cursor: not-allowed;
}
.tab-ctx-item.disabled:hover {
  background: transparent;
  color: var(--text-3);
}

.nav-right {
  margin-left: auto;
  display: flex;
  align-items: center;
  gap: 14px;
}
.nav-right .ic {
  width: 22px;
  height: 22px;
  display: flex;
  align-items: center;
  justify-content: center;
  color: #fff;
  cursor: pointer;
  opacity: 0.92;
}
.nav-right .ic:hover {
  opacity: 1;
}
/* 刷新进行中：图标旋转，给出明确反馈 */
.nav-right .ic.spinning {
  animation: headerSpin 0.6s linear;
}
@keyframes headerSpin {
  to {
    transform: rotate(360deg);
  }
}
.nav-right .divider {
  width: 1px;
  height: 22px;
  background: rgba(255, 255, 255, 0.25);
}
.admin {
  display: flex;
  align-items: center;
  gap: 8px;
  cursor: default;
}
.admin .avatar {
  width: 30px;
  height: 30px;
  border-radius: 15px;
  background: #fff;
  color: var(--primary);
  display: flex;
  align-items: center;
  justify-content: center;
  font-weight: 600;
  font-size: 13px;
}
.admin-name {
  font-size: 13px;
  color: #fff;
  max-width: 90px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
</style>
