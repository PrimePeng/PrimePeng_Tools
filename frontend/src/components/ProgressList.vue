<template>
  <div class="progress-list">
    <div v-for="(item, i) in items" :key="i" class="progress-row">
      <span class="pl">{{ item.label }}</span>
      <span class="track"><span class="fill" :style="{ width: pct(item.value) + '%' }"></span></span>
      <span class="pv">{{ item.value }}</span>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'

const props = defineProps<{ items: { label: string; value: number }[] }>()

const maxVal = computed(() => Math.max(1, ...props.items.map((i) => i.value)))

function pct(v: number): number {
  return Math.round((v / maxVal.value) * 100)
}
</script>

<style scoped>
.progress-list {
  display: flex;
  flex-direction: column;
  gap: 16px;
  margin-top: 4px;
}
.progress-row {
  display: flex;
  align-items: center;
  gap: 14px;
  font-size: 12px;
}
.progress-row .pl {
  width: 64px;
  color: var(--text);
  flex: 0 0 64px;
}
.progress-row .track {
  flex: 1;
  height: 8px;
  background: #eef2f8;
  border-radius: 4px;
  overflow: hidden;
}
.progress-row .fill {
  display: block;
  height: 100%;
  background: var(--primary);
  border-radius: 4px;
  transition: width 0.4s ease;
}
.progress-row .pv {
  width: 38px;
  text-align: right;
  color: var(--primary);
  font-weight: 600;
  flex: 0 0 38px;
}
</style>
