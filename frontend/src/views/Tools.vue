<template>
<div class="page-wrap">
  <PageView :title="'工具管理'" :subtitle="`共 ${total} 个工具`">
    <template #actions>
      <button class="btn-primary" @click="openCreate">
        <AppIcon name="plus" :size="14" /> 新建工具
      </button>
    </template>
    <div class="overview-row">
      <StatCard :value="total" label="工具总数" icon="app" accent="#2b5cfe" soft="#e8eefe" />
      <StatCard :value="enabledCount" label="已上线" icon="check" accent="#34c77b" soft="#e6f8ef" />
      <StatCard :value="pendingCount" label="待审核" icon="bell" accent="#ff9933" soft="#fff4e5" />
      <StatCard :value="categories.length" label="所属分类" icon="tags" accent="#af52de" soft="#f3e8fb" />
    </div>

    <div class="filter-row">
      <div class="filter-left">
        <div class="search-input">
          <AppIcon name="search" :size="14" />
          <input v-model="keyword" placeholder="搜索工具名称 / 类型" @keyup.enter="doSearch" />
        </div>
        <div class="status-filter">
          <select v-model="statusFilter" @change="onStatusChange">
            <option value="">全部状态</option>
            <option :value="1">已上线</option>
            <option :value="0">待审核</option>
          </select>
        </div>
      </div>
    </div>

    <BaseTable :columns="columns" :rows="rows">
      <template #cell-categoryName="{ row }">
        {{ row.categoryName || '—' }}
      </template>
      <template #cell-status="{ row }">
        <StatusTag :text="row.status === 1 ? '已上线' : '待审核'" :color="row.status === 1 ? 'green' : 'orange'" />
      </template>
      <template #actions="{ row }">
        <span class="btn-link" @click="openEdit(row)">编辑</span>
        <span class="btn-danger" @click="askDelete(row)">删除</span>
      </template>
    </BaseTable>

    <Pagination :total="total" :page="page" :page-size="pageSize" @change="changePage" />

    <BaseModal :open="modalOpen" :title="editing ? '编辑工具' : '新建工具'" @close="modalOpen = false">
      <div class="form-row">
        <label class="form-label">工具名称<span class="req">*</span></label>
        <input v-model="form.name" class="form-control" placeholder="如：JSON 格式化" />
      </div>
      <div class="form-row">
        <label class="form-label">所属分类<span class="req">*</span></label>
        <select v-model.number="form.categoryId" class="form-control">
          <option :value="0" disabled>请选择分类</option>
          <option v-for="c in categories" :key="c.id" :value="c.id">{{ c.name }}</option>
        </select>
      </div>
      <div class="form-row">
        <label class="form-label">工具类型</label>
        <input v-model="form.type" class="form-control" placeholder="如：开发工具" />
      </div>
      <div class="form-row">
        <label class="form-label">入口路径</label>
        <input v-model="form.entry" class="form-control" placeholder="如：/tools/json" />
      </div>
      <div class="form-row">
        <label class="form-label">图标</label>
        <input v-model="form.icon" class="form-control" placeholder="emoji 或字符" />
      </div>
      <div class="form-row">
        <label class="form-label">描述</label>
        <textarea v-model="form.description" class="form-control" placeholder="工具说明"></textarea>
      </div>
      <div class="form-row">
        <label class="form-label">扩展配置 (JSON)</label>
        <textarea v-model="form.config" class="form-control" placeholder='{"key":"value"}'></textarea>
      </div>
      <div class="form-row" style="flex-direction: row; gap: 16px">
        <div style="flex: 1">
          <label class="form-label">排序</label>
          <input v-model.number="form.sort" type="number" class="form-control" />
        </div>
        <div style="flex: 1">
          <label class="form-label">状态</label>
          <select v-model.number="form.status" class="form-control">
            <option :value="1">已上线</option>
            <option :value="0">待审核</option>
          </select>
        </div>
      </div>
      <template #footer>
        <button class="btn-ghost" @click="modalOpen = false">取消</button>
        <button class="btn-primary" :disabled="saving" @click="save">{{ saving ? '保存中…' : '保存' }}</button>
      </template>
    </BaseModal>
  </PageView>

  <ConfirmDialog
    :open="confirmOpen"
    :danger="true"
    :message="confirmMessage"
    confirm-text="删除"
    @confirm="confirmDelete"
    @close="confirmOpen = false"
  />

</div>
</template>

<script setup lang="ts">
import { ref, reactive, computed, onMounted, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import BaseTable from '@/components/BaseTable.vue'
import Pagination from '@/components/Pagination.vue'
import BaseModal from '@/components/BaseModal.vue'
import StatusTag from '@/components/StatusTag.vue'
import AppIcon from '@/components/AppIcon.vue'
import PageView from '@/components/PageView.vue'
import ConfirmDialog from '@/components/ConfirmDialog.vue'
import StatCard from '@/components/StatCard.vue'
import { useList } from '@/composables/useList'
import { listResource, createResource, updateResource } from '@/api/resource'
import type { Tool, Category } from '@/types'

const route = useRoute()
const router = useRouter()

// 初始状态筛选来自 URL（如侧边栏「待审核」?status=0），保证菜单高亮与列表一致
const statusFilter = ref<string>((route.query.status as string) ?? '')
const { list, total, page, pageSize, keyword, changePage, remove, load } = useList<Tool>('tools', () =>
  statusFilter.value !== '' ? { status: Number(statusFilter.value) } : {},
)
const categories = ref<Category[]>([])

const rows = computed(() =>
  list.value.map((t) => ({
    ...t,
    categoryName: t.category?.name || '',
  })),
)
const enabledCount = computed(() => list.value.filter((t) => t.status === 1).length)
const pendingCount = computed(() => list.value.filter((t) => t.status === 0).length)

const columns = [
  { key: 'id', title: 'ID', width: 70 },
  { key: 'name', title: '工具名称' },
  { key: 'categoryName', title: '所属分类', width: 140 },
  { key: 'type', title: '类型', width: 130 },
  { key: 'entry', title: '入口路径' },
  { key: 'status', title: '状态', width: 110 },
]

// 搜索/翻页：load() 已通过 useList 的 extra 自动带上 status 筛选
async function doSearch() {
  page.value = 1
  await load()
}

// 下拉切换状态：同步到 URL，侧边栏高亮与列表过滤一并联动
function onStatusChange() {
  router.push({
    path: '/tools',
    query: statusFilter.value !== '' ? { status: statusFilter.value } : {},
  })
}

// 路由 query 变化（点侧边栏「全部工具 / 待审核」）时，同步筛选并刷新
watch(
  () => route.query.status,
  (s) => {
    statusFilter.value = (s as string) ?? ''
    doSearch()
  },
)

const modalOpen = ref(false)
const editing = ref<Tool | null>(null)
const saving = ref(false)
const form = reactive<{
  name: string
  categoryId: number
  type: string
  icon: string
  entry: string
  description: string
  config: string
  sort: number
  status: number
}>({
  name: '',
  categoryId: 0,
  type: '',
  icon: '',
  entry: '',
  description: '',
  config: '',
  sort: 0,
  status: 1,
})

function resetForm() {
  form.name = ''
  form.categoryId = categories.value[0]?.id || 0
  form.type = ''
  form.icon = ''
  form.entry = ''
  form.description = ''
  form.config = ''
  form.sort = 0
  form.status = 1
}

function openCreate() {
  editing.value = null
  resetForm()
  modalOpen.value = true
}

function openEdit(row: Tool) {
  editing.value = row
  form.name = row.name
  form.categoryId = row.categoryId
  form.type = row.type
  form.icon = row.icon
  form.entry = row.entry
  form.description = row.description
  form.config = row.config
  form.sort = row.sort
  form.status = row.status
  modalOpen.value = true
}

async function save() {
  if (!form.name || !form.categoryId) return
  saving.value = true
  try {
    if (editing.value) {
      await updateResource<Tool>('tools', editing.value.id, { ...form })
    } else {
      await createResource<Tool>('tools', { ...form })
    }
    modalOpen.value = false
    load()
  } finally {
    saving.value = false
  }
}

const confirmOpen = ref(false)
const confirmMessage = ref('')
const pendingRow = ref<Tool | null>(null)

function askDelete(row: Tool) {
  pendingRow.value = row
  confirmMessage.value = `确认删除工具「${row.name}」？`
  confirmOpen.value = true
}
async function doDelete(row: Tool) {
  await remove(row.id)
}
function confirmDelete() {
  if (pendingRow.value) doDelete(pendingRow.value)
}

onMounted(async () => {
  const res = await listResource<Category>('categories', { pageSize: 100 })
  categories.value = res.list
  if (!form.categoryId) form.categoryId = categories.value[0]?.id || 0
})
</script>
