<template>
  <BaseModal :open="open" :title="title" @close="onClose">
    <div class="cd-box">
      <span class="cd-icon" :class="{ danger }">
        <AppIcon :name="icon" :size="20" />
      </span>
      <div class="cd-text">
        <p class="cd-msg">{{ message }}</p>
        <p v-if="hint" class="cd-hint">{{ hint }}</p>
      </div>
    </div>
    <template #footer>
      <button class="cd-btn cd-ghost" @click="onClose">{{ cancelText }}</button>
      <button
        class="cd-btn cd-primary"
        :class="{ danger }"
        :disabled="loading"
        @click="onConfirm"
      >
        {{ loading ? (loadingText || confirmText) : confirmText }}
      </button>
    </template>
  </BaseModal>
</template>

<script setup lang="ts">
import BaseModal from './BaseModal.vue'
import AppIcon from './AppIcon.vue'

const props = withDefaults(
  defineProps<{
    open: boolean
    title?: string
    message: string
    hint?: string
    confirmText?: string
    cancelText?: string
    danger?: boolean
    icon?: string
    loading?: boolean
    loadingText?: string
  }>(),
  {
    title: '提示',
    confirmText: '确定',
    cancelText: '取消',
    danger: false,
    icon: 'trash',
  },
)

const emit = defineEmits<{ confirm: []; close: [] }>()

function onClose() {
  emit('close')
}
function onConfirm() {
  emit('confirm')
}
</script>

<style scoped>
.cd-box {
  display: flex;
  align-items: flex-start;
  gap: 14px;
  padding: 6px 2px;
}
.cd-icon {
  flex-shrink: 0;
  width: 42px;
  height: 42px;
  border-radius: 50%;
  display: flex;
  align-items: center;
  justify-content: center;
  background: #e8eeff;
  color: var(--primary);
}
.cd-icon.danger {
  background: #ffeaea;
  color: var(--red);
}
.cd-text {
  min-width: 0;
  padding-top: 2px;
}
.cd-msg {
  margin: 0;
  font-size: 14px;
  line-height: 1.6;
  color: var(--text);
}
.cd-hint {
  margin: 6px 0 0;
  font-size: 12px;
  line-height: 1.6;
  color: var(--text-3);
}
.cd-btn {
  height: 34px;
  padding: 0 18px;
  font-size: 13px;
  border-radius: var(--radius-btn, 6px);
  cursor: pointer;
  border: 1px solid transparent;
  font-family: inherit;
}
.cd-ghost {
  background: var(--card);
  color: var(--text-2);
  border-color: var(--border-2);
}
.cd-ghost:hover {
  background: #f4f7fb;
}
.cd-primary {
  background: var(--primary);
  color: #fff;
}
.cd-primary.danger {
  background: var(--red);
}
.cd-primary:disabled {
  opacity: 0.6;
  cursor: not-allowed;
}
</style>
