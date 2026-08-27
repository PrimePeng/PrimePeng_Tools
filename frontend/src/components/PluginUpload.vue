<template>
  <div
    class="upload"
    :class="{ dragging, disabled }"
    @click="pick"
    @dragover.prevent="dragging = true"
    @dragleave.prevent="dragging = false"
    @drop.prevent="onDrop"
  >
    <input
      ref="input"
      type="file"
      class="native"
      accept=".zip,.tgz,.gz"
      :disabled="disabled"
      @change="onChange"
    />
    <template v-if="!modelValue">
      <span class="up-icon"><AppIcon name="upload" :size="22" /></span>
      <div class="up-text">点击选择，或将插件压缩包拖拽到此处</div>
      <div v-if="hint" class="up-hint">{{ hint }}</div>
    </template>
    <div v-else class="file-chip" @click.stop>
      <span class="f-icon"><AppIcon name="file" :size="18" /></span>
      <span class="f-meta">
        <span class="f-name">{{ modelValue.name }}</span>
        <span class="f-size">{{ formatSize(modelValue.size) }}</span>
      </span>
      <button
        class="f-remove"
        type="button"
        :disabled="disabled"
        title="移除"
        @click.stop="clear"
      >
        <AppIcon name="close" :size="14" />
      </button>
    </div>
  </div>
</template>

<script setup lang="ts">
import { ref } from 'vue'
import AppIcon from './AppIcon.vue'

const props = withDefaults(
  defineProps<{
    modelValue: File | null
    hint?: string
    disabled?: boolean
  }>(),
  { hint: '', disabled: false },
)
const emit = defineEmits<{
  (e: 'update:modelValue', v: File | null): void
  (e: 'error', msg: string): void
}>()

const input = ref<HTMLInputElement | null>(null)
const dragging = ref(false)

// 浏览器文件选择器的 accept 不支持双扩展名（.tar.gz 会被忽略导致无法选中），
// 因此用 .gz 命中「*.tar.gz」，再用 .tgz 命中「*.tgz」、.zip 命中「*.zip」。
// 这里额外做一层显式校验，给选错类型的用户一个清晰提示，而不是静默失败。
const ALLOWED = ['.zip', '.tar.gz', '.tgz']
function isAllowed(name: string) {
  const n = name.toLowerCase()
  return ALLOWED.some((ext) => n.endsWith(ext))
}

function pick() {
  if (props.disabled) return
  input.value?.click()
}
function select(f: File | null | undefined) {
  if (!f) return
  if (!isAllowed(f.name)) {
    emit('error', `不支持的文件类型：${f.name}（仅支持 .zip / .tar.gz / .tgz）`)
    return
  }
  emit('update:modelValue', f)
}
function onChange(e: Event) {
  select((e.target as HTMLInputElement).files?.[0])
}
function onDrop(e: DragEvent) {
  dragging.value = false
  if (props.disabled) return
  select(e.dataTransfer?.files?.[0])
}
function clear() {
  emit('update:modelValue', null)
  if (input.value) input.value.value = ''
}
function formatSize(n: number) {
  if (n < 1024) return n + ' B'
  if (n < 1024 * 1024) return (n / 1024).toFixed(1) + ' KB'
  return (n / 1024 / 1024).toFixed(1) + ' MB'
}
</script>

<style scoped>
.upload {
  position: relative;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 8px;
  min-height: 132px;
  padding: 20px;
  /* 虚线边框 + 浅底，符合后台上传区惯例 */
  border: 1.5px dashed var(--border-2);
  border-radius: var(--radius-sm);
  background: var(--bg);
  cursor: pointer;
  text-align: center;
  transition: border-color 0.15s, background 0.15s;
}
.upload:hover {
  border-color: var(--primary);
  background: var(--primary-light);
}
.upload.dragging {
  border-color: var(--primary);
  background: var(--primary-light);
}
.upload.disabled {
  cursor: not-allowed;
  opacity: 0.6;
}
.upload .native {
  display: none;
}
.up-icon {
  color: var(--primary);
}
.up-text {
  font-size: 13px;
  color: var(--text-2);
}
.up-hint {
  font-size: 12px;
  color: var(--text-3);
  line-height: 1.5;
}
.file-chip {
  display: flex;
  align-items: center;
  gap: 10px;
  width: 100%;
  padding: 10px 12px;
  background: var(--card);
  border: 1px solid var(--border-2);
  border-radius: var(--radius-btn);
}
.f-icon {
  flex: 0 0 auto;
  color: var(--primary);
}
.f-meta {
  display: flex;
  flex-direction: column;
  gap: 2px;
  min-width: 0;
  flex: 1;
  text-align: left;
}
.f-name {
  font-size: 13px;
  color: var(--text);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.f-size {
  font-size: 12px;
  color: var(--text-3);
}
.f-remove {
  flex: 0 0 auto;
  width: 24px;
  height: 24px;
  border-radius: 6px;
  display: flex;
  align-items: center;
  justify-content: center;
  color: var(--text-3);
  background: var(--bg);
}
.f-remove:hover {
  color: var(--red);
  background: #fff1f1;
}
</style>
