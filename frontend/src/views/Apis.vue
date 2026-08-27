<template>
<div class="page-wrap">
  <PageView :title="'接口管理'" :subtitle="`共 ${total} 个接口`">
    <template #actions>
      <button class="btn-primary" @click="openCreate">
        <AppIcon name="plus" :size="14" /> 新建接口
      </button>
    </template>
    <div class="overview-row">
      <StatCard :value="total" label="接口总数" icon="api" accent="#2b5cfe" soft="#e8eefe" />
      <StatCard :value="authCount" label="需鉴权" icon="lock" accent="#ff9933" soft="#fff4e5" />
      <StatCard :value="enabledCount" label="已启用" icon="check" accent="#34c77b" soft="#e6f8ef" />
      <StatCard :value="groups.length" label="分组数" icon="folder" accent="#af52de" soft="#f3e8fb" />
    </div>

    <div class="filter-row">
      <div class="filter-left">
        <div class="search-input">
          <AppIcon name="search" :size="14" />
          <input v-model="keyword" placeholder="搜索接口名称 / 路径" @keyup.enter="search" />
        </div>
      </div>
    </div>

    <BaseTable :columns="columns" :rows="rows">
      <template #cell-method="{ row }">
        <span class="method" :class="'m-' + row.method">{{ row.method }}</span>
      </template>
      <template #cell-auth="{ row }">
        <StatusTag :text="row.auth ? '需鉴权' : '公开'" :color="row.auth ? 'blue' : 'gray'" />
      </template>
      <template #cell-status="{ row }">
        <StatusTag :text="row.status === 1 ? '启用' : '停用'" :color="row.status === 1 ? 'green' : 'gray'" />
      </template>
      <template #actions="{ row }">
        <span class="btn-link" @click="openEdit(row)">编辑</span>
        <span class="btn-danger" @click="askDelete(row)">删除</span>
      </template>
    </BaseTable>

    <Pagination :total="total" :page="page" :page-size="pageSize" @change="changePage" />

    <BaseModal :open="modalOpen" :title="editing ? '编辑接口' : '新建接口'" @close="modalOpen = false">
      <div class="form-row">
        <label class="form-label">接口名称<span class="req">*</span></label>
        <input v-model="form.name" class="form-control" placeholder="如：获取工具列表" />
      </div>
      <div class="form-row" style="flex-direction: row; gap: 16px">
        <div style="flex: 0 0 120px">
          <label class="form-label">方法</label>
          <select v-model="form.method" class="form-control">
            <option>GET</option>
            <option>POST</option>
            <option>PUT</option>
            <option>DELETE</option>
          </select>
        </div>
        <div style="flex: 1">
          <label class="form-label">路径<span class="req">*</span></label>
          <input v-model="form.path" class="form-control" placeholder="/api/tools" />
        </div>
      </div>
      <div class="form-row">
        <label class="form-label">分组</label>
        <input v-model="form.group" class="form-control" placeholder="如：工具 / 用户" />
      </div>
      <div class="form-row">
        <label class="form-label">描述</label>
        <textarea v-model="form.description" class="form-control" placeholder="接口说明"></textarea>
      </div>
      <div class="form-row" style="flex-direction: row; align-items: center; gap: 24px">
        <label style="display: flex; align-items: center; gap: 8px; font-size: 13px; color: var(--text-2)">
          <input type="checkbox" v-model="form.auth" /> 需要鉴权
        </label>
        <div style="display: flex; align-items: center; gap: 8px">
          <span class="form-label" style="margin: 0">状态</span>
          <select v-model.number="form.status" class="form-control" style="width: 120px">
            <option :value="1">启用</option>
            <option :value="0">停用</option>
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
import { ref, reactive, computed } from 'vue'
import BaseTable from '@/components/BaseTable.vue'
import Pagination from '@/components/Pagination.vue'
import BaseModal from '@/components/BaseModal.vue'
import StatusTag from '@/components/StatusTag.vue'
import AppIcon from '@/components/AppIcon.vue'
import PageView from '@/components/PageView.vue'
import ConfirmDialog from '@/components/ConfirmDialog.vue'
import StatCard from '@/components/StatCard.vue'
import { useList } from '@/composables/useList'
import { createResource, updateResource } from '@/api/resource'
import type { ApiItem } from '@/types'

const { list, total, page, pageSize, keyword, changePage, search, remove, load } = useList<ApiItem>('apis')

const rows = computed(() => list.value.map((a) => ({ ...a })))
const authCount = computed(() => list.value.filter((a) => a.auth).length)
const enabledCount = computed(() => list.value.filter((a) => a.status === 1).length)
const groups = computed(() => Array.from(new Set(list.value.map((a) => a.group).filter(Boolean))))

const columns = [
  { key: 'id', title: 'ID', width: 70 },
  { key: 'name', title: '接口名称' },
  { key: 'method', title: '方法', width: 100 },
  { key: 'path', title: '路径' },
  { key: 'group', title: '分组', width: 120 },
  { key: 'auth', title: '鉴权', width: 110 },
  { key: 'status', title: '状态', width: 110 },
]

const modalOpen = ref(false)
const editing = ref<ApiItem | null>(null)
const saving = ref(false)
const form = reactive<{
  name: string
  method: string
  path: string
  group: string
  auth: boolean
  description: string
  status: number
}>({
  name: '',
  method: 'GET',
  path: '',
  group: '',
  auth: false,
  description: '',
  status: 1,
})

function resetForm() {
  form.name = ''
  form.method = 'GET'
  form.path = ''
  form.group = ''
  form.auth = false
  form.description = ''
  form.status = 1
}

function openCreate() {
  editing.value = null
  resetForm()
  modalOpen.value = true
}

function openEdit(row: ApiItem) {
  editing.value = row
  form.name = row.name
  form.method = row.method
  form.path = row.path
  form.group = row.group
  form.auth = row.auth
  form.description = row.description
  form.status = row.status
  modalOpen.value = true
}

async function save() {
  if (!form.name || !form.path) return
  saving.value = true
  try {
    if (editing.value) {
      await updateResource<ApiItem>('apis', editing.value.id, { ...form })
    } else {
      await createResource<ApiItem>('apis', { ...form })
    }
    modalOpen.value = false
    load()
  } finally {
    saving.value = false
  }
}

const confirmOpen = ref(false)
const confirmMessage = ref('')
const pendingRow = ref<ApiItem | null>(null)

function askDelete(row: ApiItem) {
  pendingRow.value = row
  confirmMessage.value = `确认删除接口「${row.name}」？`
  confirmOpen.value = true
}
async function doDelete(row: ApiItem) {
  await remove(row.id)
}
function confirmDelete() {
  if (pendingRow.value) doDelete(pendingRow.value)
}
</script>

<style scoped>
.method {
  font-size: 11px;
  font-weight: 700;
  padding: 2px 6px;
  border-radius: 4px;
}
.m-GET {
  color: #2b5cfe;
  background: #e8eefe;
}
.m-POST {
  color: #34c77b;
  background: #e6f8ef;
}
.m-PUT {
  color: #ff9933;
  background: #fff4e5;
}
.m-DELETE {
  color: #f63a4d;
  background: #fde8ea;
}
</style>
