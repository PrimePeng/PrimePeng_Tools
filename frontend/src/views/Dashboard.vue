<template>
  <PageView :title="'仪表盘'">
  <div class="dashboard">
    <!-- KPI -->
    <div class="kpi-container" v-if="data">
      <StatCard
        v-for="(k, i) in data.kpis"
        :key="i"
        :label="k.label"
        :value="k.value"
        :unit="k.unit"
        :icon="k.icon"
        :accent="k.accent"
        :soft="k.soft"
      />
    </div>

    <!-- Row 1: 趋势折线 + 最近活动 -->
    <div class="chart-row row-1" v-if="data">
      <Panel class="chart-line" title="近 6 个月增长趋势">
        <LineChart :labels="data.trend.labels" :series="data.trend.series" />
        <div class="legend">
          <span v-for="s in data.trend.series" :key="s.name">
            <i :style="{ background: s.color }"></i>{{ s.name }}
          </span>
        </div>
      </Panel>

      <Panel class="chart-alert" title="最近新增工具">
        <table class="alert-table">
          <thead>
            <tr>
              <th>名称</th>
              <th>分类</th>
              <th>状态</th>
              <th>时间</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="(r, i) in data.recent" :key="i" :class="{ active: i === 1 }">
              <td>{{ r.name }}</td>
              <td>{{ r.category || '—' }}</td>
              <td>
                <StatusTag
                  :text="r.status === 1 ? '已上线' : '待审核'"
                  :color="r.status === 1 ? 'green' : 'orange'"
                />
              </td>
              <td class="t-gray">{{ r.time }}</td>
            </tr>
          </tbody>
        </table>
      </Panel>
    </div>

    <!-- Row 2: 分类分布进度 + 雷达 -->
    <div class="chart-row row-2" v-if="data">
      <Panel title="各分类工具数量">
        <ProgressList :items="data.progress" />
      </Panel>

      <Panel title="分类覆盖雷达">
        <RadarChart :axes="data.radar.axes" :values="data.radar.values" />
      </Panel>
    </div>

    <div v-if="!data" class="loading">加载中…</div>
  </div>
  </PageView>
</template>

<script setup lang="ts">
import { ref, onMounted } from 'vue'
import LineChart from '@/components/LineChart.vue'
import RadarChart from '@/components/RadarChart.vue'
import ProgressList from '@/components/ProgressList.vue'
import StatusTag from '@/components/StatusTag.vue'
import PageView from '@/components/PageView.vue'
import StatCard from '@/components/StatCard.vue'
import Panel from '@/components/Panel.vue'
import { dashboardStats } from '@/api/resource'
import type { DashboardData } from '@/types'

const data = ref<DashboardData | null>(null)

onMounted(async () => {
  try {
    data.value = await dashboardStats()
  } catch {
    /* 错误已由拦截器处理 */
  }
})
</script>

<style scoped>
.dashboard {
  display: flex;
  flex-direction: column;
  gap: 20px;
}
.t-gray {
  color: var(--text-3);
}
.loading {
  color: var(--text-3);
  text-align: center;
  padding: 40px;
}
</style>
