<template>
<div class="page-wrap">
  <PageView :title="'管理员管理'" :subtitle="`共 ${total} 个管理员`">
    <template #actions>
      <button class="btn-primary" @click="openCreate">
        <AppIcon name="plus" :size="14" /> 新建管理员
      </button>
    </template>
    <div class="overview-row">
      <StatCard :value="total" label="管理员总数" icon="user" accent="#2b5cfe" soft="#e8eefe" />
      <StatCard :value="superCount" label="超级管理员" icon="shield" accent="#af52de" soft="#f3e8fb" />
      <StatCard :value="enabledCount" label="已启用" icon="check" accent="#34c77b" soft="#e6f8ef" />
      <StatCard :value="disabledCount" label="已禁用" icon="lock" accent="#ff9933" soft="#fff4e5" />
    </div>

    <div class="filter-row">
      <div class="filter-left">
        <div class="search-input">
          <AppIcon name="search" :size="14" />
          <input v-model="keyword" placeholder="搜索用户名 / 姓名" @keyup.enter="search" />
        </div>
      </div>
    </div>

    <BaseTable :columns="columns" :rows="rows">
      <template #cell-role="{ row }">
        <StatusTag :text="roleText(row.role)" :color="roleColor(row.role)" />
      </template>
      <template #cell-status="{ row }">
        <StatusTag :text="row.status === 1 ? '启用' : '禁用'" :color="row.status === 1 ? 'green' : 'gray'" />
      </template>
      <template #actions="{ row }">
        <span class="btn-link" @click="openEdit(row)">编辑</span>
        <span class="btn-danger" @click="askDelete(row)">删除</span>
      </template>
    </BaseTable>

    <Pagination :total="total" :page="page" :page-size="pageSize" @change="changePage" />

    <BaseModal :open="modalOpen" :title="editing ? '编辑管理员' : '新建管理员'" @close="modalOpen = false">
      <div class="form-row">
        <label class="form-label">用户名<span class="req">*</span></label>
        <input v-model="form.username" class="form-control" :disabled="!!editing" placeholder="登录用户名" />
      </div>
      <div class="form-row">
        <label class="form-label">姓名</label>
        <input v-model="form.name" class="form-control" placeholder="显示名称" />
      </div>
      <div class="form-row">
        <label class="form-label">角色</label>
        <select v-model="form.role" class="form-control">
          <option value="super">超级管理员</option>
          <option value="editor">编辑</option>
          <option value="viewer">只读</option>
        </select>
      </div>
      <div class="form-row">
        <label class="form-label">{{ editing ? '重置密码（留空不修改）' : '初始密码' }}</label>
        <input v-model="form.password" type="password" class="form-control" :placeholder="editing ? '留空则不修改' : '默认 123456'" />
      </div>
      <div class="form-row">
        <label class="form-label">状态</label>
        <select v-model.number="form.status" class="form-control">
          <option :value="1">启用</option>
          <option :value="0">禁用</option>
        </select>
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
import type { Admin } from '@/types'

const { list, total, page, pageSize, keyword, changePage, search, remove, load } = useList<Admin>('admins')

const rows = computed(() => list.value.map((a) => ({ ...a })))
const superCount = computed(() => list.value.filter((a) => a.role === 'super').length)
const enabledCount = computed(() => list.value.filter((a) => a.status === 1).length)
const disabledCount = computed(() => list.value.filter((a) => a.status === 0).length)

const columns = [
  { key: 'id', title: 'ID', width: 70 },
  { key: 'username', title: '用户名' },
  { key: 'name', title: '姓名' },
  { key: 'role', title: '角色', width: 130 },
  { key: 'status', title: '状态', width: 110 },
]

function roleText(r: string) {
  return r === 'super' ? '超级管理员' : r === 'editor' ? '编辑' : '只读'
}
function roleColor(r: string): 'purple' | 'blue' | 'gray' {
  return r === 'super' ? 'purple' : r === 'editor' ? 'blue' : 'gray'
}

const modalOpen = ref(false)
const editing = ref<Admin | null>(null)
const saving = ref(false)
const form = reactive<{
  username: string
  name: string
  role: string
  password: string
  status: number
}>({
  username: '',
  name: '',
  role: 'editor',
  password: '',
  status: 1,
})

function resetForm() {
  form.username = ''
  form.name = ''
  form.role = 'editor'
  form.password = ''
  form.status = 1
}

function openCreate() {
  editing.value = null
  resetForm()
  modalOpen.value = true
}

function openEdit(row: Admin) {
  editing.value = row
  form.username = row.username
  form.name = row.name
  form.role = row.role
  form.password = ''
  form.status = row.status
  modalOpen.value = true
}

async function save() {
  if (!form.username) return
  saving.value = true
  try {
    const payload: any = {
      name: form.name,
      role: form.role,
      status: form.status,
    }
    if (form.password) payload.password = form.password
    if (editing.value) {
      await updateResource<Admin>('admins', editing.value.id, payload)
    } else {
      payload.username = form.username
      if (!form.password) payload.password = '123456'
      await createResource<Admin>('admins', payload)
    }
    modalOpen.value = false
    load()
  } finally {
    saving.value = false
  }
}

const confirmOpen = ref(false)
const confirmMessage = ref('')
const pendingRow = ref<Admin | null>(null)

function askDelete(row: Admin) {
  pendingRow.value = row
  confirmMessage.value = `确认删除管理员「${row.username}」？`
  confirmOpen.value = true
}
async function doDelete(row: Admin) {
  await remove(row.id)
}
function confirmDelete() {
  if (pendingRow.value) doDelete(pendingRow.value)
}
</script>
