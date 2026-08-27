<template>
  <div class="layout">
    <!-- 壳：顶部栏 + 侧边导航，组合为一个整体 -->
    <AppHeader />
    <div class="body">
      <aside class="sidebar">
        <SideMenu :items="menu" />
      </aside>

      <!-- 内容区域：一个整体，由各页面通过路由注入 -->
      <main class="main">
        <!-- 刷新时从顶部扫过的高亮进度条（仅刷新时出现，不随普通导航触发） -->
        <div v-if="refreshing" :key="refreshTick" class="refresh-bar"></div>
        <div class="content">
          <router-view v-slot="{ Component }">
            <!--
              全局路由过渡：
              - key 绑定 routeKey（route.fullPath + 刷新计数）：导航切换或点击刷新都会改变 key，
                触发「淡入 + 上浮 + 去模糊」过渡，同时强制重挂组件（重跑 onMounted 重新拉数据）。
              - 过渡动画样式必须放在【全局】<style> 里（见文件末尾），不能放在 scoped 内：
                transition 的 *-active 类加在子路由组件根 DOM 上，scoped 隔离会导致动画不生效、
                animationend 永不触发，元素卡在 opacity:0 → 白屏。踩过坑。
            -->
            <transition name="route" mode="out-in">
              <div :key="routeKey" class="route-view">
                <component :is="Component" />
              </div>
            </transition>
          </router-view>
        </div>
      </main>
    </div>
  </div>
</template>

<script setup lang="ts">
import { ref, computed, provide } from 'vue'
import { useRoute } from 'vue-router'
import SideMenu from '@/components/SideMenu.vue'
import AppHeader from '@/components/AppHeader.vue'
import { menu } from '@/lib/menu'

// 顶部栏「刷新」用的自增 key：点击刷新时 +1，迫使当前路由组件重新挂载（重跑 onMounted → 重新拉取数据），
// 但不会整页 reload，因此顶部标签栏（useTabs）等壳层状态得以保留。
const refreshTick = ref(0)
// 刷新进行中的标记：驱动内容区动画与顶部刷新图标旋转，约 600ms 后自动复位。
const refreshing = ref(false)
let refreshTimer: ReturnType<typeof setTimeout> | undefined
provide('triggerRefresh', () => {
  refreshTick.value++
  refreshing.value = true
  if (refreshTimer) clearTimeout(refreshTimer)
  refreshTimer = setTimeout(() => (refreshing.value = false), 600)
})
provide('refreshing', refreshing)

// 路由过渡用的 key：路由路径变化（导航）或点击刷新（refreshTick 变化）都会改变，
// 触发 <transition> 的进入动画并强制重挂组件。
const route = useRoute()
const routeKey = computed(() => `${route.fullPath}#${refreshTick.value}`)
</script>

<style scoped>
.layout {
  position: fixed;
  inset: 5px;
  display: flex;
  flex-direction: column;
  background: var(--card);
  border-radius: 16px;
  overflow: hidden;
  box-shadow: 0 8px 30px rgba(43, 92, 254, 0.08);
}
.body {
  display: flex;
  flex: 1;
  min-height: 0;
  min-width: 0;
  background: var(--primary);
}

/* 侧边栏（壳的一部分） */
.sidebar {
  width: 220px;
  flex: 0 0 220px;
  background: var(--card);
  border-right: 1px solid var(--border);
  padding: 16px 12px;
  display: flex;
  flex-direction: column;
  gap: 6px;
  overflow-y: auto;
  /* 预留滚动槽，避免行内滚动条啃掉宽度导致与顶栏不对齐 */
  scrollbar-gutter: stable;
  /* 顶部两角收进蓝色顶栏：仅左上角圆角 */
  border-radius: 14px 0 0 0;
}

/* 主内容（壳的一部分，内容承载区） */
.main {
  position: relative;
  flex: 1;
  display: flex;
  flex-direction: column;
  min-width: 0;
  /* 顶部两角收进蓝色顶栏：仅右上角圆角 */
  border-radius: 0 14px 0 0;
  overflow: hidden;
}
.content {
  flex: 1;
  min-height: 0;
  background: var(--bg);
  overflow-y: auto;
  /* 预留滚动槽，右侧灰色背景始终铺满到内容区边缘，与顶部蓝色栏对齐 */
  scrollbar-gutter: stable;
}
/* 路由过渡的单根包裹层：必须单一元素根才能被 <transition> 动画；
   min-height:100% 让它至少填满内容区，内容超长时由 .content 滚动。 */
.route-view {
  min-height: 100%;
}

/* 刷新进度条：从左侧扫过的高亮渐变，播放完淡出（仅刷新时出现，不随导航触发） */
.refresh-bar {
  position: absolute;
  top: 0;
  left: 0;
  height: 3px;
  width: 100%;
  z-index: 6;
  background: linear-gradient(
    90deg,
    transparent 0%,
    var(--primary) 45%,
    var(--primary-light) 55%,
    transparent 100%
  );
  box-shadow: 0 0 8px rgba(43, 92, 254, 0.45);
  transform-origin: left center;
  animation: refreshSweep 0.6s ease-out forwards;
}
@keyframes refreshSweep {
  0% {
    transform: scaleX(0);
    opacity: 1;
  }
  70% {
    opacity: 1;
  }
  100% {
    transform: scaleX(1);
    opacity: 0;
  }
}
</style>

<!-- 全局（非 scoped）样式：路由过渡动画必须放这里。
     因为 transition 的 *-active 类加在子路由组件的根 DOM 上，scoped 隔离会让这些类匹配不到、
     动画无法应用，从而导致 animationend 永不触发、元素卡在 opacity:0 白屏。 -->
<style>
.route-enter-active {
  animation: routeIn 0.4s cubic-bezier(0.22, 1, 0.36, 1);
}
.route-leave-active {
  animation: routeOut 0.18s ease-in forwards;
}
@keyframes routeIn {
  from {
    opacity: 0;
    transform: translateY(10px);
    filter: blur(3px);
  }
  to {
    opacity: 1;
    transform: translateY(0);
    filter: blur(0);
  }
}
@keyframes routeOut {
  from {
    opacity: 1;
    transform: translateY(0);
  }
  to {
    opacity: 0;
    transform: translateY(-6px);
  }
}

/* 页面级单根包裹层：用于把「PageView + 弹窗(ConfirmDialog)」这类多根组件包成单一根，
   消除其被 <transition> 包裹时 Vue 报的 "non-element root node that cannot be animated" 警告，
   同时让该页的切换过渡动画能正常作用。display:contents 让它不产生布局盒子，不改变原页面布局。 */
.page-wrap {
  display: contents;
}
</style>
