<template>
  <div class="pagination">
    <span class="total">共 {{ total }} 条 / 每页 {{ pageSize }} 条</span>
    <div class="pager" v-if="totalPages > 0">
      <span class="pg" :class="{ disabled: page <= 1 }" @click="go(page - 1)">‹</span>
      <template v-for="p in pageList" :key="p">
        <span v-if="p === '...'" class="pg dots">⋯</span>
        <span v-else class="pg" :class="{ active: p === page }" @click="go(p)">{{ p }}</span>
      </template>
      <span class="pg" :class="{ disabled: page >= totalPages }" @click="go(page + 1)">›</span>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'

const props = defineProps<{ total: number; page: number; pageSize: number }>()
const emit = defineEmits<{ change: [page: number] }>()

const totalPages = computed(() => Math.max(1, Math.ceil(props.total / props.pageSize)))

const pageList = computed(() => {
  const tp = totalPages.value
  const cur = props.page
  if (tp <= 7) {
    return Array.from({ length: tp }, (_, i) => i + 1)
  }
  const list: (number | '...')[] = [1]
  const start = Math.max(2, cur - 1)
  const end = Math.min(tp - 1, cur + 1)
  if (start > 2) list.push('...')
  for (let i = start; i <= end; i++) list.push(i)
  if (end < tp - 1) list.push('...')
  list.push(tp)
  return list
})

function go(p: number) {
  if (p < 1 || p > totalPages.value || p === props.page) return
  emit('change', p)
}
</script>

<style scoped>
.pagination {
  display: flex;
  align-items: center;
  justify-content: space-between;
  height: 56px;
}
.total {
  color: var(--text-3);
  font-size: 13px;
}
.pager {
  display: flex;
  gap: 8px;
}
.pg {
  min-width: 32px;
  height: 32px;
  padding: 0 8px;
  border: 1px solid var(--border);
  border-radius: 4px;
  background: #fff;
  display: flex;
  align-items: center;
  justify-content: center;
  color: var(--text);
  font-size: 13px;
  cursor: pointer;
}
.pg.active {
  background: var(--primary);
  border-color: var(--primary);
  color: #fff;
}
.pg.dots {
  border: none;
  background: none;
  cursor: default;
}
.pg.disabled {
  opacity: 0.4;
  cursor: not-allowed;
}
</style>
