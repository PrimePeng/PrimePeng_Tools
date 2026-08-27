<template>
  <div class="panel">
    <div v-if="title" class="title-row">
      <span class="chev">«</span>
      <span class="ttl">{{ title }}</span>
    </div>
    <slot />
  </div>
</template>

<script setup lang="ts">
// 标准化卡片容器。所有带标题的内容块统一引用，不再各自复制 .card + .title-row 结构。
// class 透传到根节点，因此可像 <Panel class="chart-line" title="..."> 这样叠加布局类。
defineProps<{ title?: string }>()
</script>

<style scoped>
.panel {
  background: var(--card);
  border-radius: var(--radius-card);
  padding: 18px;
  display: flex;
  flex-direction: column;
  min-width: 0;
}
.title-row {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-bottom: 12px;
}
.title-row .chev {
  color: var(--text-3);
  font-size: 14px;
  cursor: pointer;
}
.title-row .ttl {
  font-size: 14px;
  color: var(--text);
  font-weight: 600;
}
</style>
