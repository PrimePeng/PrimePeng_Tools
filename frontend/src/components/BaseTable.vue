<template>
  <div class="table-card">
    <table class="data">
      <thead>
        <tr>
          <th
            v-for="col in columns"
            :key="col.key"
            :style="{ width: col.width ? col.width + 'px' : 'auto' }"
          >
            {{ col.title }}
          </th>
          <th v-if="$slots.actions" :style="{ width: (actionsWidth ?? 200) + 'px' }">操作</th>
        </tr>
      </thead>
      <tbody>
        <tr v-for="(row, ri) in rows" :key="ri" :class="{ active: ri === activeIndex }">
          <td v-for="col in columns" :key="col.key">
            <slot :name="'cell-' + col.key" :row="row">{{ row[col.key] }}</slot>
          </td>
          <td v-if="$slots.actions">
            <slot name="actions" :row="row" />
          </td>
        </tr>
        <tr v-if="rows.length === 0">
          <td :colspan="columns.length + ($slots.actions ? 1 : 0)" class="empty">
            暂无数据
          </td>
        </tr>
      </tbody>
    </table>
  </div>
</template>

<script setup lang="ts">
defineProps<{
  columns: { key: string; title: string; width?: number }[]
  rows: any[]
  activeIndex?: number
  actionsWidth?: number
}>()
</script>

<style scoped>
.table-card {
  background: var(--card);
  border: 1px solid var(--border);
  border-radius: var(--radius-card);
  overflow: hidden;
}
table.data {
  width: 100%;
  border-collapse: collapse;
  font-size: 13px;
}
table.data thead th {
  background: #f8fafd;
  height: 48px;
  text-align: left;
  padding: 0 16px;
  color: var(--text-3);
  font-weight: 400;
  font-size: 12px;
  border-bottom: 1px solid var(--border);
}
table.data tbody td {
  padding: 0 16px;
  height: 56px;
  color: var(--text);
  border-bottom: 1px solid var(--border);
}
table.data tbody tr:last-child td {
  border-bottom: none;
}
table.data tbody tr.active {
  background: var(--primary-light);
}
table.data tbody tr.active td {
  color: var(--primary);
}
.empty {
  text-align: center;
  color: var(--text-3);
  height: 80px !important;
}
</style>
