<template>
  <div ref="root" class="action-menu">
    <button
      type="button"
      class="trigger"
      :class="{ active: open }"
      :title="title"
      @click="open = !open"
    >
      <slot name="trigger">
        <AppIcon name="more" :size="18" />
      </slot>
    </button>
    <Teleport to="body">
      <transition name="pop">
        <div v-if="open" ref="popEl" class="pop" :class="align" :style="popStyle">
          <template v-for="(it, i) in items" :key="i">
            <div v-if="it.divider" class="divider"></div>
            <button
              v-else
              type="button"
              class="item"
              :class="{ danger: it.danger, disabled: it.disabled }"
              :disabled="it.disabled"
              @click="choose(it)"
            >
              <AppIcon v-if="it.icon" :name="it.icon" :size="15" />
              <span class="item-label">{{ it.label }}</span>
            </button>
          </template>
        </div>
      </transition>
    </Teleport>
  </div>
</template>

<script setup lang="ts">
import { ref, watch, nextTick, onMounted, onBeforeUnmount } from 'vue'
import AppIcon from './AppIcon.vue'

export interface MenuItem {
  key: string
  label: string
  icon?: string
  danger?: boolean
  disabled?: boolean
  divider?: boolean
}

const props = withDefaults(
  defineProps<{ items: MenuItem[]; align?: 'left' | 'right'; title?: string }>(),
  { align: 'right', title: '操作' },
)
const emit = defineEmits<{ (e: 'select', key: string): void }>()

const open = ref(false)
const root = ref<HTMLElement | null>(null)
const popEl = ref<HTMLElement | null>(null)
// 浮层用 fixed 定位到 body（经 Teleport），避免被父级 overflow 裁剪。
const popStyle = ref<Record<string, string>>({})

function choose(it: MenuItem) {
  if (it.disabled || it.divider) return
  open.value = false
  emit('select', it.key)
}

// 根据触发按钮位置计算浮层坐标；底部空间不足时改为向上展开。
function position() {
  if (!root.value || !popEl.value) return
  const btn = root.value.querySelector('.trigger') as HTMLElement | null
  if (!btn) return
  const r = btn.getBoundingClientRect()
  const h = popEl.value.offsetHeight
  const gap = 6
  let top = r.bottom + gap
  if (top + h > window.innerHeight && r.top - gap - h > 0) {
    top = r.top - gap - h
  }
  const s: Record<string, string> = { top: `${Math.round(top)}px` }
  if (props.align === 'right') {
    s.right = `${Math.round(window.innerWidth - r.right)}px`
  } else {
    s.left = `${Math.round(r.left)}px`
  }
  popStyle.value = s
}

function onDocClick(e: MouseEvent) {
  if (!open.value) return
  const t = e.target as Node
  if (root.value?.contains(t) || popEl.value?.contains(t)) return
  open.value = false
}
function onViewportChange() {
  if (open.value) position()
}

watch(open, async (v) => {
  if (v) {
    await nextTick()
    position()
  }
})

onMounted(() => {
  document.addEventListener('click', onDocClick)
  window.addEventListener('resize', onViewportChange)
  window.addEventListener('scroll', onViewportChange, true)
})
onBeforeUnmount(() => {
  document.removeEventListener('click', onDocClick)
  window.removeEventListener('resize', onViewportChange)
  window.removeEventListener('scroll', onViewportChange, true)
})
</script>

<style scoped>
.action-menu {
  position: relative;
  display: inline-block;
}
.trigger {
  width: 32px;
  height: 32px;
  border-radius: 8px;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  color: var(--text-2);
  background: transparent;
  border: 1px solid transparent;
  transition: background 0.12s, color 0.12s;
}
.trigger:hover {
  background: var(--bg);
  color: var(--primary);
}
.trigger.active {
  background: var(--primary-light);
  color: var(--primary);
}
.pop {
  position: fixed;
  min-width: 150px;
  padding: 6px;
  background: var(--card);
  border: 1px solid var(--border-2);
  border-radius: var(--radius-sm);
  box-shadow: 0 8px 24px rgba(20, 30, 60, 0.12);
  z-index: 1000;
}
.item {
  display: flex;
  align-items: center;
  gap: 8px;
  width: 100%;
  padding: 8px 10px;
  border-radius: 6px;
  color: var(--text);
  font-size: 13px;
  text-align: left;
  background: transparent;
}
.item:hover {
  background: var(--bg);
}
.item.danger {
  color: var(--red);
}
.item.danger:hover {
  background: #fff1f1;
}
.item.disabled,
.item:disabled {
  color: var(--text-3);
  cursor: not-allowed;
  background: transparent;
}
.item-label {
  flex: 1;
}
.divider {
  height: 1px;
  background: var(--border);
  margin: 5px 6px;
  pointer-events: none;
}
.pop-enter-active,
.pop-leave-active {
  transition: opacity 0.12s, transform 0.12s;
}
.pop-enter-from,
.pop-leave-to {
  opacity: 0;
  transform: translateY(-4px);
}
</style>
