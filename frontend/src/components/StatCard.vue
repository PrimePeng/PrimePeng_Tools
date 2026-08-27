<template>
  <div class="stat-card" :class="{ plain: !accent }">
    <div class="stat-meta">
      <div class="stat-num">
        <span class="num">{{ value }}</span>
        <span v-if="unit" class="unit">{{ unit }}</span>
      </div>
      <div class="stat-label">{{ label }}</div>
    </div>
    <span class="stat-icon" :class="{ plain: !accent }" :style="iconStyle">
      <AppIcon v-if="icon" :name="icon" :size="22" :style="{ color: accent || 'var(--icon-gray)' }" />
      <i v-else :style="dotStyle"></i>
    </span>
  </div>
</template>

<script setup lang="ts">
// 标准化 KPI / 概览卡片。所有页面统一引用，不再各自复制 .ov-card 内联结构。
// accent + soft 不传时为灰色风格（首页仪表盘），传入则为彩色风格（列表页概览）。
// icon 存在时渲染真实线性图标（AppIcon），否则回退为彩色圆点（列表页旧用法兼容）。
import { computed } from 'vue'
import AppIcon from '@/components/AppIcon.vue'

const props = defineProps<{
  value: number | string
  label: string
  unit?: string
  icon?: string // AppIcon 图标名；不传则显示圆点
  accent?: string // 图标/数字主题色
  soft?: string // 图标底色
}>()

const iconStyle = computed(() => (props.soft ? { background: props.soft } : {}))
const dotStyle = computed(() => (props.accent ? { background: props.accent } : {}))
</script>

<style scoped>
.stat-card {
  background: var(--card);
  border-radius: var(--radius-card);
  padding: 18px;
  display: flex;
  align-items: center;
  gap: 14px;
  /* 关键：允许在网格中收缩，配合父级自适应避免溢出 */
  min-width: 0;
}
/* 灰色风格（默认，首页仪表盘）：卡片独立灰色底 + 小圆角，与原始模板一致 */
.stat-card.plain {
  background: var(--card-gray);
  border-radius: var(--radius-sm);
}
.stat-meta {
  display: flex;
  flex-direction: column;
  gap: 8px;
  min-width: 0;
}
.stat-num {
  display: flex;
  align-items: baseline;
  gap: 4px;
}
.stat-num .num {
  font-size: 30px;
  font-weight: 700;
  color: var(--text);
  line-height: 1;
}
.stat-num .unit {
  font-size: 13px;
  color: var(--text-3);
}
.stat-label {
  font-size: 13px;
  color: var(--text-3);
}
.stat-icon {
  margin-left: auto;
  width: 42px;
  height: 42px;
  border-radius: 21px;
  display: flex;
  align-items: center;
  justify-content: center;
  flex: 0 0 42px;
}
.stat-icon i {
  width: 18px;
  height: 18px;
  border-radius: 2px;
  display: block;
}
/* 灰色风格（默认，首页）：底色与原点走令牌色 */
.stat-icon.plain {
  background: var(--border-2);
}
.stat-icon.plain i {
  background: var(--icon-gray);
}
</style>
