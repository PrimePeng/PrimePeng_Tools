<template>
  <transition name="fade">
    <div v-if="visible" class="modal-mask" @click.self="close">
      <div class="modal">
        <div class="m-head">
          <div class="m-title">
            插件路由 · {{ name }}
            <span class="m-sub">共 {{ routes.length }} 条</span>
          </div>
          <button class="m-close" type="button" title="关闭" @click="close">
            <AppIcon name="close" :size="16" />
          </button>
        </div>

        <div class="m-body">
          <div v-if="routes.length === 0" class="m-state">该插件暂未声明路由。</div>
          <ul v-else class="routes">
            <li v-for="r in sorted" :key="r.method + r.path" class="route">
              <div class="r-top">
                <span class="r-method" :class="methodClass(r.method)">{{ r.method }}</span>
                <code class="r-path" :title="fullPath(r.path)" @click="copy(fullPath(r.path))">
                  {{ fullPath(r.path) }}
                </code>
                <span class="r-auth" :class="r.public ? 'pub' : 'auth'">
                  {{ r.public ? '公开' : '需鉴权' }}
                </span>
              </div>
              <div v-if="r.summary" class="r-summary">{{ r.summary }}</div>
            </li>
          </ul>
        </div>

        <div class="m-foot">
          <button class="btn-ghost" @click="close">关闭</button>
        </div>
      </div>
    </div>
  </transition>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import AppIcon from './AppIcon.vue'
import type { PluginRoute } from '@/api/plugins'

const props = withDefaults(
  defineProps<{ name: string; routes: PluginRoute[]; visible: boolean }>(),
  { visible: false, routes: () => [] },
)
const emit = defineEmits<{ (e: 'close'): void }>()

// 对外可访问的完整路径。插件路由挂载在 /api 组下，版本前缀默认 v1
// （与 backend internal/pluginmanager/manager.go 的 apiVersion 默认一致）。
function fullPath(path: string) {
  const p = path.startsWith('/') ? path : '/' + path
  return `/api/v1/plugin/${props.name}${p}`
}

function methodClass(method: string) {
  return 'm-' + (method || 'GET').toUpperCase()
}

const sorted = computed(() =>
  [...props.routes].sort((a, b) => a.path.localeCompare(b.path)),
)

function copy(text: string) {
  navigator.clipboard?.writeText(text).catch(() => {})
}
function close() {
  emit('close')
}
</script>

<style scoped>
.modal-mask {
  position: fixed;
  inset: 0;
  background: rgba(20, 30, 60, 0.42);
  display: flex;
  align-items: center;
  justify-content: center;
  z-index: 100;
}
.modal {
  width: 560px;
  max-width: calc(100vw - 32px);
  max-height: calc(100vh - 64px);
  display: flex;
  flex-direction: column;
  background: var(--card);
  border: 1px solid var(--border);
  border-radius: var(--radius-card);
  overflow: hidden;
}
.m-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 14px 18px;
  border-bottom: 1px solid var(--border);
}
.m-title {
  font-size: 14px;
  font-weight: 600;
  color: var(--text);
  display: flex;
  align-items: baseline;
  gap: 8px;
}
.m-sub {
  font-size: 12px;
  font-weight: 400;
  color: var(--text-3);
}
.m-close {
  width: 28px;
  height: 28px;
  border-radius: 6px;
  display: flex;
  align-items: center;
  justify-content: center;
  color: var(--text-3);
  background: transparent;
}
.m-close:hover {
  color: var(--text);
  background: var(--bg);
}
.m-body {
  padding: 12px 18px;
  overflow-y: auto;
}
.m-state {
  font-size: 13px;
  color: var(--text-3);
  text-align: center;
  padding: 16px 0;
}
.routes {
  list-style: none;
  margin: 0;
  padding: 0;
  display: flex;
  flex-direction: column;
  gap: 10px;
}
.route {
  padding: 10px 12px;
  background: var(--bg);
  border: 1px solid var(--border);
  border-radius: 8px;
}
.r-top {
  display: flex;
  align-items: center;
  gap: 10px;
}
.r-method {
  flex-shrink: 0;
  min-width: 48px;
  text-align: center;
  font-size: 12px;
  font-weight: 700;
  padding: 3px 8px;
  border-radius: 4px;
  letter-spacing: 0.3px;
}
.m-get {
  background: #e6f8ef;
  color: #1f9d57;
}
.m-post {
  background: #e8eefe;
  color: #2b5cfe;
}
.m-put {
  background: #fff3e6;
  color: #d97a16;
}
.m-delete {
  background: #ffeaea;
  color: #e23a3a;
}
.r-path {
  flex: 1;
  min-width: 0;
  font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
  font-size: 12.5px;
  color: var(--text);
  cursor: pointer;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.r-path:hover {
  color: var(--primary);
}
.r-auth {
  flex-shrink: 0;
  font-size: 11px;
  padding: 2px 7px;
  border-radius: 10px;
}
.r-auth.pub {
  background: #e6f8ef;
  color: #1f9d57;
}
.r-auth.auth {
  background: #f1f3f7;
  color: var(--text-3);
}
.r-summary {
  margin-top: 6px;
  font-size: 12px;
  line-height: 1.5;
  color: var(--text-3);
}
.m-foot {
  display: flex;
  justify-content: flex-end;
  padding: 14px 18px;
  border-top: 1px solid var(--border);
  background: var(--bg);
}
.btn-ghost {
  height: 34px;
  padding: 0 16px;
  font-size: 13px;
  border-radius: var(--radius-btn);
  cursor: pointer;
  border: 1px solid var(--border-2);
  background: var(--card);
  color: var(--text-2);
}
.fade-enter-active,
.fade-leave-active {
  transition: opacity 0.15s;
}
.fade-enter-from,
.fade-leave-to {
  opacity: 0;
}
</style>
