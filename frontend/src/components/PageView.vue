<template>
  <div class="page-view">
    <header v-if="title || $slots.actions" class="page-head">
      <div class="page-titles">
        <h2 class="page-title">{{ title }}</h2>
        <span v-if="subtitle" class="page-subtitle">{{ subtitle }}</span>
      </div>
      <div class="page-actions"><slot name="actions" /></div>
    </header>
    <div class="page-body">
      <slot />
    </div>
  </div>
</template>

<script setup lang="ts">
// 标准内容容器：所有页面统一引用，无需重复写内边距/间距与标题栏。
// title / subtitle 可选；不传 title 且不传 actions 时不渲染标题栏，保持现有视觉不变。
defineProps<{ title?: string; subtitle?: string }>()
</script>

<style scoped>
.page-view {
  display: flex;
  flex-direction: column;
  gap: 20px;
  padding: 24px;
  min-height: 100%;
}
.page-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
}
.page-titles {
  display: flex;
  align-items: baseline;
  gap: 10px;
  min-width: 0;
}
.page-title {
  font-size: 18px;
  font-weight: 600;
  color: var(--text);
  margin: 0;
}
.page-subtitle {
  font-size: 13px;
  color: var(--text-3);
  white-space: nowrap;
}
.page-actions {
  display: flex;
  align-items: center;
  gap: 10px;
  flex-shrink: 0;
}
.page-body {
  display: flex;
  flex-direction: column;
  gap: 20px;
  min-width: 0;
}
</style>
