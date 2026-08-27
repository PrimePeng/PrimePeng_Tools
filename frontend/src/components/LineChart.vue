<template>
  <svg :viewBox="`0 0 ${W} ${H}`" width="100%" height="100%" preserveAspectRatio="none" class="line-chart">
    <!-- 网格横线 -->
    <line
      v-for="(gy, i) in gridYs"
      :key="'g' + i"
      :x1="padL"
      :y1="gy"
      :x2="W - padR"
      :y2="gy"
      stroke="#EFEFF6"
      stroke-width="1"
    />
    <!-- Y 轴基线 -->
    <line :x1="padL" :y1="padT" :x2="padL" :y2="H - padB" stroke="#2B5CFE" stroke-width="1" />

    <!-- Y 轴刻度标签 -->
    <text
      v-for="(yl, i) in yLabels"
      :key="'y' + i"
      :x="padL - 8"
      :y="gridYs[i] + 4"
      font-size="10"
      fill="#9AA1B0"
      text-anchor="end"
    >
      {{ yl }}
    </text>

    <!-- 每条数据系列 -->
    <g v-for="(s, si) in series" :key="'s' + si">
      <polyline
        :points="pointsFor(s.data)"
        fill="none"
        :stroke="s.color"
        stroke-width="2"
      />
      <g :fill="s.color">
        <circle
          v-for="(p, pi) in coords(s.data)"
          :key="'c' + pi"
          :cx="p.x"
          :cy="p.y"
          r="3"
        />
      </g>
    </g>

    <!-- X 轴标签 -->
    <text
      v-for="(xl, xi) in labels"
      :key="'x' + xi"
      :x="xAt(xi)"
      :y="H - padB + 16"
      font-size="10"
      fill="#9AA1B0"
      text-anchor="middle"
    >
      {{ xl }}
    </text>
  </svg>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import type { Series } from '@/types'

const props = withDefaults(
  defineProps<{ labels: string[]; series: Series[] }>(),
  { labels: () => [], series: () => [] },
)

const W = 600
const H = 220
const padL = 40
const padR = 20
const padT = 20
const padB = 34

const allValues = computed(() =>
  props.series.flatMap((s) => s.data),
)
const maxVal = computed(() => {
  const m = Math.max(1, ...allValues.value)
  // 向上取整到漂亮的刻度
  const digits = Math.pow(10, Math.floor(Math.log10(m)))
  return Math.ceil(m / digits) * digits
})

const gridYs = computed(() => {
  const lines = 4
  const arr: number[] = []
  for (let i = 0; i <= lines; i++) {
    arr.push(padT + ((H - padT - padB) * i) / lines)
  }
  return arr
})
const yLabels = computed(() => {
  const lines = 4
  const arr: string[] = []
  for (let i = lines; i >= 0; i--) {
    arr.push(String(Math.round((maxVal.value * i) / lines)))
  }
  return arr
})

function xAt(i: number): number {
  const innerW = W - padL - padR
  if (props.labels.length <= 1) return padL + innerW / 2
  return padL + (innerW * i) / (props.labels.length - 1)
}
function yFor(v: number): number {
  const innerH = H - padT - padB
  return padT + innerH * (1 - v / maxVal.value)
}
function coords(data: number[]) {
  return data.map((v, i) => ({ x: xAt(i), y: yFor(v) }))
}
function pointsFor(data: number[]): string {
  return coords(data)
    .map((p) => `${p.x.toFixed(1)},${p.y.toFixed(1)}`)
    .join(' ')
}
</script>

<style scoped>
/* 在等高卡片（.chart-row.row-1 stretch）里，折线图随父卡高度自适应填充，
   不再锁死 aspect-ratio，避免被拉伸时上下留白。退化场景（窄屏换行）靠
   min-height 兜底，不会被压扁。 */
.line-chart {
  width: 100%;
  flex: 1 1 auto;
  min-height: 220px;
  height: auto;
  display: block;
}
</style>
