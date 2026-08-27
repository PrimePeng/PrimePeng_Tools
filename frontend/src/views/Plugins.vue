<template>
<div class="page-wrap">
  <PageView title="插件管理" :subtitle="`共 ${list.length} 个插件`">
    <template #actions>
      <button class="btn-ghost" :disabled="loading" @click="load">
        <AppIcon name="refresh" :size="14" /> 刷新
      </button>
      <button class="btn-primary" @click="toggleInstall">
        <AppIcon name="plus" :size="14" /> 安装插件
      </button>
    </template>

    <div v-if="showInstall" class="install-card">
      <div class="ic-head">
        <div class="ic-title">安装插件</div>
        <button class="ic-close" type="button" :disabled="installing" title="关闭" @click="closeInstall">
          <AppIcon name="close" :size="16" />
        </button>
      </div>
      <div class="ic-body">
        <div class="form-row">
          <label class="form-label">插件压缩包</label>
          <PluginUpload
            v-model="installFile"
            :disabled="installing"
            hint="上传 .zip / .tar.gz 压缩包，包内需含 manifest.json（含 name）与可执行的插件二进制；插件名称以 manifest.json 为准，无需手填"
            @error="onUploadError"
          />
        </div>
        <div v-if="installMsg" class="ic-msg" :class="{ err: installErr }">
          <AppIcon :name="installErr ? 'close' : 'check'" :size="14" />
          {{ installMsg }}
        </div>
      </div>
      <div class="ic-foot">
        <button class="btn-primary" :disabled="!installFile || installing" @click="install">
          {{ installing ? '安装中…' : '上传并安装' }}
        </button>
        <button class="btn-ghost" :disabled="installing" @click="closeInstall">取消</button>
      </div>
    </div>

    <div class="overview-row">
      <StatCard :value="list.length" label="插件总数" icon="gear" accent="#2B5CFE" soft="#E8EEFE" />
      <StatCard :value="runningCount" label="运行中" icon="refresh" accent="#34C77B" soft="#E6F8EF" />
      <StatCard :value="disabledCount" label="已停用" icon="lock" accent="#9AA1B0" soft="#F1F3F7" />
      <StatCard :value="routeTotal" label="路由总数" icon="api" accent="#AF52DE" soft="#F3E8FB" />
    </div>

    <Panel title="插件列表">
      <BaseTable :columns="columns" :rows="list" :actions-width="96">
        <template #cell-status="{ row }">
          <div class="status-cell">
            <StatusTag :text="statusText(row)" :color="statusColor(row)" />
            <div v-if="(row.status === 'error' || row.status === 'missing') && row.error" class="err-reason" :title="row.error">
              {{ row.error }}
            </div>
          </div>
        </template>
        <template #cell-enabled="{ row }">
          <span :class="['dot', row.enabled ? 'on' : 'off']"></span>
          {{ row.enabled ? '启用' : '停用' }}
        </template>
        <template #cell-route_count="{ row }">
          <button
            v-if="row.routes && row.routes.length"
            class="link-btn"
            type="button"
            @click="openRoutes(row)"
          >
            查看 {{ row.routes.length }} 条
          </button>
          <span v-else class="muted">—</span>
        </template>
        <template #actions="{ row }">
          <ActionMenu :items="rowItems(row)" align="right" @select="(k) => onSelect(row, k)" />
        </template>
      </BaseTable>
    </Panel>

    <PluginRoutesModal
      :name="routesName"
      :routes="routesData"
      :visible="routesOpen"
      @close="routesOpen = false"
    />
  </PageView>

  <ConfirmDialog
    :open="confirmOpen"
    :danger="true"
    :message="confirmMessage"
    confirm-text="卸载"
    title="卸载插件"
    @confirm="confirmUninstall"
    @close="confirmOpen = false"
  />

</div>
</template>

<script setup lang="ts">
import { ref, computed, onMounted } from 'vue'
import { useRouter } from 'vue-router'
import PageView from '@/components/PageView.vue'
import Panel from '@/components/Panel.vue'
import StatCard from '@/components/StatCard.vue'
import BaseTable from '@/components/BaseTable.vue'
import StatusTag from '@/components/StatusTag.vue'
import AppIcon from '@/components/AppIcon.vue'
import ConfirmDialog from '@/components/ConfirmDialog.vue'
import PluginUpload from '@/components/PluginUpload.vue'
import PluginRoutesModal from '@/components/PluginRoutesModal.vue'
import ActionMenu, { type MenuItem } from '@/components/ActionMenu.vue'
import {
  listPlugins,
  reloadPlugin,
  installPlugin,
  enablePlugin,
  disablePlugin,
  uninstallPlugin,
  type PluginInfo,
  type PluginRoute,
} from '@/api/plugins'

const list = ref<PluginInfo[]>([])
const loading = ref(false)
const router = useRouter()

// 安装面板状态。
const showInstall = ref(false)
const installFile = ref<File | null>(null)
const installing = ref(false)
const installMsg = ref('')
const installErr = ref(false)

// 路由明细弹窗状态：把挤在表格单元格里的路由清单挪到弹窗里结构化展示。
const routesName = ref('')
const routesData = ref<PluginRoute[]>([])
const routesOpen = ref(false)
function openRoutes(row: PluginInfo) {
  routesName.value = row.name
  routesData.value = row.routes || []
  routesOpen.value = true
}

const columns = [
  { key: 'name', title: '名称' },
  { key: 'version', title: '版本' },
  { key: 'status', title: '状态' },
  { key: 'enabled', title: '启用' },
  { key: 'route_count', title: '路由' },
]

const runningCount = computed(() => list.value.filter((p) => p.status === 'running').length)
const disabledCount = computed(() => list.value.filter((p) => p.status === 'disabled').length)
const routeTotal = computed(() => list.value.reduce((s, p) => s + (p.route_count || 0), 0))

function statusText(p: PluginInfo) {
  switch (p.status) {
    case 'running': return '运行中'
    case 'disabled': return '已停用'
    case 'missing': return '缺失'
    case 'error': return '异常'
    default: return p.status
  }
}
function statusColor(p: PluginInfo) {
  switch (p.status) {
    case 'running': return 'green'
    case 'disabled': return 'gray'
    case 'missing': return 'orange'
    case 'error': return 'red'
    default: return 'gray'
  }
}

// 每行的操作菜单项：运行中→停用，否则→启用；重新加载始终可选（缺失时禁用）；
// 分隔线后挂卸载（危险）。
function rowItems(row: PluginInfo): MenuItem[] {
  const items: MenuItem[] = []
  // 插件若自带设置页（settings_page）或声明了设置 schema，都显示「设置」入口，
  // 二者统一跳转到独立设置页面：前者以 iframe 加载插件 UI，后者由主程序按 schema 渲染表单。
  if (row.settings_page || (row.settings && row.settings.length > 0)) {
    items.push({ key: 'settings', label: '设置', icon: 'settings' })
  }
  if (row.status === 'running') {
    items.push({ key: 'disable', label: '停用', icon: 'lock' })
  } else {
    items.push({ key: 'enable', label: '启用', icon: 'unlock', disabled: row.status === 'missing' })
  }
  items.push({ key: 'reload', label: '重新加载', icon: 'refresh', disabled: row.status === 'missing' })
  items.push({ key: 'divider', label: '', divider: true })
  items.push({ key: 'uninstall', label: '卸载', icon: 'trash', danger: true })
  return items
}

function onSelect(row: PluginInfo, key: string) {
  if (key === 'settings') {
    router.push({ name: 'plugin-settings', params: { name: row.name } })
  }
  else if (key === 'disable') disable(row)
  else if (key === 'enable') enable(row)
  else if (key === 'reload') reload(row)
  else if (key === 'uninstall') askUninstall(row)
}

async function load() {
  loading.value = true
  try {
    list.value = await listPlugins()
  } catch (e) {
    console.error(e)
  } finally {
    loading.value = false
  }
}

function toggleInstall() {
  showInstall.value = !showInstall.value
}
function closeInstall() {
  showInstall.value = false
  resetInstall()
}
function resetInstall() {
  installFile.value = null
  installMsg.value = ''
  installErr.value = false
}
function onUploadError(msg: string) {
  installErr.value = true
  installMsg.value = msg
}

async function install() {
  if (!installFile.value) return
  installing.value = true
  installMsg.value = ''
  installErr.value = false
  try {
    await installPlugin(installFile.value)
    installMsg.value = '安装成功'
    await load()
    setTimeout(() => closeInstall(), 700)
  } catch (e: any) {
    installErr.value = true
    installMsg.value = '失败：' + (e?.message || e)
  } finally {
    installing.value = false
  }
}

async function reload(row: PluginInfo) {
  await reloadPlugin(row.name)
  await load()
}
async function enable(row: PluginInfo) {
  await enablePlugin(row.name)
  await load()
}
async function disable(row: PluginInfo) {
  await disablePlugin(row.name)
  await load()
}
const confirmOpen = ref(false)
const confirmMessage = ref('')
const pendingRow = ref<PluginInfo | null>(null)

function askUninstall(row: PluginInfo) {
  pendingRow.value = row
  confirmMessage.value = `确定卸载插件「${row.name}」？该操作会删除其二进制文件。`
  confirmOpen.value = true
}
async function doUninstall(row: PluginInfo) {
  await uninstallPlugin(row.name)
  await load()
}
function confirmUninstall() {
  if (pendingRow.value) doUninstall(pendingRow.value)
}

onMounted(load)
</script>

<style scoped>
.status-cell {
  display: flex;
  flex-direction: column;
  gap: 4px;
  align-items: flex-start;
}
.err-reason {
  max-width: 320px;
  font-size: 11px;
  line-height: 1.4;
  color: #ff3d3d;
  background: #fff1f1;
  border: 1px solid #ffd9d9;
  border-radius: 4px;
  padding: 3px 6px;
  word-break: break-all;
}
.install-card {
  background: var(--card);
  border: 1px solid var(--border);
  border-radius: var(--radius-card);
  overflow: hidden;
}
.ic-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 14px 18px;
  border-bottom: 1px solid var(--border);
}
.ic-title {
  font-size: 14px;
  font-weight: 600;
  color: var(--text);
}
.ic-close {
  width: 28px;
  height: 28px;
  border-radius: 6px;
  display: flex;
  align-items: center;
  justify-content: center;
  color: var(--text-3);
  background: transparent;
}
.ic-close:hover {
  color: var(--text);
  background: var(--bg);
}
.ic-close:disabled {
  opacity: 0.5;
  cursor: not-allowed;
}
.ic-body {
  padding: 18px;
  display: flex;
  flex-direction: column;
  gap: 16px;
}
.ic-foot {
  display: flex;
  justify-content: flex-end;
  gap: 10px;
  padding: 14px 18px;
  border-top: 1px solid var(--border);
  background: var(--bg);
}
.ic-msg {
  display: flex;
  align-items: center;
  gap: 6px;
  font-size: 13px;
  color: var(--green);
}
.ic-msg.err {
  color: var(--red);
}
.dot {
  display: inline-block;
  width: 8px;
  height: 8px;
  border-radius: 50%;
  margin-right: 6px;
  vertical-align: middle;
}
.dot.on {
  background: #34c77b;
}
.dot.off {
  background: #c4c9d4;
}
.link-btn {
  height: 26px;
  padding: 0 10px;
  font-size: 12px;
  border-radius: 6px;
  border: 1px solid var(--border-2);
  background: var(--card);
  color: var(--primary);
  cursor: pointer;
}
.link-btn:hover {
  border-color: var(--primary);
  background: #eef2fe;
}
.muted {
  color: var(--text-3);
}
</style>
