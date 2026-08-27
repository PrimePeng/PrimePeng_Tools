<template>
  <svg viewBox="0 0 280 240" width="100%" height="100%" class="radar">
    <!-- 同心多边形网格 -->
    <polygon
      v-for="(ring, ri) in rings"
      :key="'r' + ri"
      :points="ring"
      fill="none"
      stroke="#E5EAF2"
      stroke-width="1"
    />
    <!-- 轴线 -->
    <line
      v-for="(p, pi) in axisPoints"
      :key="'a' + pi"
      :x1="cx"
      :y1="cy"
      :x2="p.x"
      :y2="p.y"
      stroke="#E5EAF2"
      stroke-width="1"
    />
    <!-- 数据多边形 -->
    <polygon
      :points="dataPoints"
      fill="rgba(43,92,254,0.15)"
      stroke="#2B5CFE"
      stroke-width="2"
    />
    <g fill="#2B5CFE">
      <circle v-for="(p, pi) in dataCoords" :key="'d' + pi" :cx="p.x" :cy="p.y" r="4" />
    </g>
    <!-- 轴标签 -->
    <text
      v-for="(lab, li) in axes"
      :key="'l' + li"
      :x="labelPoints[li].x"
      :y="labelPoints[li].y"
      font-size="11"
      :fill="li % 2 === 0 ? '#3B4252' : '#5B6378'"
      :text-anchor="labelPoints[li].anchor"
    >
      {{ lab }}
    </text>
  </svg>
</template>

<script setup lang="ts">
import { computed } from 'vue'

const props = withDefaults(
  defineProps<{ axes: string[]; values: number[] }>(),
  { axes: () => [], values: () => [] },
)

const cx = 140
const cy = 112
const radius = 78

function pointAt(index: number, total: number, r: number) {
  const angle = -Math.PI / 2 + (index * 2 * Math.PI) / total
  return {
    x: cx + r * Math.cos(angle),
    y: cy + r * Math.sin(angle),
  }
}

const n = computed(() => Math.max(props.axes.length, 3))

const axisPoints = computed(() => {
  const arr: { x: number; y: number }[] = []
  for (let i = 0; i < n.value; i++) arr.push(pointAt(i, n.value, radius))
  return arr
})

const rings = computed(() => {
  const out: string[] = []
  for (let ring = 1; ring <= 3; ring++) {
    const r = (radius * ring) / 3
    const pts = axisPoints.value
      .map((p) => `${p.x.toFixed(1)},${p.y.toFixed(1)}`)
      .join(' ')
    out.push(pts)
  }
  return out
})

const maxV = computed(() => Math.max(1, ...props.values))

const dataCoords = computed(() => {
  const arr: { x: number; y: number }[] = []
  for (let i = 0; i < n.value; i++) {
    const v = props.values[i] ?? 0
    arr.push(pointAt(i, n.value, radius * (v / maxV.value)))
  }
  return arr
})
const dataPoints = computed(() =>
  dataCoords.value.map((p) => `${p.x.toFixed(1)},${p.y.toFixed(1)}`).join(' '),
)

const labelPoints = computed(() => {
  const arr: { x: number; y: number; anchor: string }[] = []
  for (let i = 0; i < n.value; i++) {
    const p = pointAt(i, n.value, radius + 16)
    let anchor = 'middle'
    if (p.x < cx - 5) anchor = 'end'
    else if (p.x > cx + 5) anchor = 'start'
    arr.push({ x: p.x, y: p.y + 4, anchor })
  }
  return arr
})
</script>

<style scoped>
.radar {
  width: 100%;
  aspect-ratio: 280 / 240;
  max-height: 210px;
  height: auto;
  display: block;
  margin: 0 auto;
}
</style>
