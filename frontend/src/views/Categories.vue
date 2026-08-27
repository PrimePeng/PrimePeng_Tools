<template>
<div class="page-wrap">
  <PageView :title="'分类管理'" :subtitle="`共 ${total} 个分类`">
    <template #actions>
      <button class="btn-primary" @click="openCreate">
        <AppIcon name="plus" :size="14" /> 新建分类
      </button>
    </template>
    <!-- 概览 -->
    <div class="overview-row">
      <StatCard :value="total" label="分类总数" icon="tags" accent="#2b5cfe" soft="#e8eefe" />
      <StatCard :value="enabledCount" label="已启用" icon="check" accent="#34c77b" soft="#e6f8ef" />
      <StatCard :value="disabledCount" label="已停用" icon="lock" accent="#af52de" soft="#f3e8fb" />
      <StatCard :value="list.length || 0" label="当前页" icon="file" accent="#ff9933" soft="#fff4e5" />
    </div>

    <!-- 筛选 -->
    <div class="filter-row">
      <div class="filter-left">
        <div class="search-input">
          <AppIcon name="search" :size="14" />
          <input v-model="keyword" placeholder="搜索分类名称" @keyup.enter="search" />
        </div>
      </div>
    </div>

    <!-- 表格 -->
    <BaseTable :columns="columns" :rows="rows">
      <template #cell-status="{ row }">
        <StatusTag :text="row.status === 1 ? '启用' : '停用'" :color="row.status === 1 ? 'green' : 'gray'" />
      </template>
      <template #actions="{ row }">
        <span class="btn-link" @click="openEdit(row)">编辑</span>
        <span class="btn-danger" @click="askDelete(row)">删除</span>
      </template>
    </BaseTable>

    <Pagination :total="total" :page="page" :page-size="pageSize" @change="changePage" />

    <!-- 新建/编辑弹窗 -->
    <BaseModal :open="modalOpen" :title="editing ? '编辑分类' : '新建分类'" @close="modalOpen = false">
      <div class="form-row">
        <label class="form-label">分类名称<span class="req">*</span></label>
        <input v-model="form.name" class="form-control" placeholder="如：实用工具" />
      </div>
      <div class="form-row">
        <label class="form-label">图标字符</label>
        <input v-model="form.icon" class="form-control" placeholder="如：tool / emoji" />
      </div>
      <div class="form-row">
        <label class="form-label">排序</label>
        <input v-model.number="form.sort" type="number" class="form-control" />
      </div>
      <div class="form-row">
        <label class="form-label">状态</label>
        <select v-model.number="form.status" class="form-control">
          <option :value="1">启用</option>
          <option :value="0">停用</option>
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
import type { Category } from '@/types'

const { list, total, page, pageSize, keyword, changePage, search, remove, load } = useList<Category>('categories')

const rows = computed(() => list.value.map((c) => ({ ...c })))
const enabledCount = computed(() => list.value.filter((c) => c.status === 1).length)
const disabledCount = computed(() => list.value.filter((c) => c.status === 0).length)

const columns = [
  { key: 'id', title: 'ID', width: 80 },
  { key: 'name', title: '分类名称' },
  { key: 'icon', title: '图标', width: 120 },
  { key: 'sort', title: '排序', width: 100 },
  { key: 'status', title: '状态', width: 110 },
]

const modalOpen = ref(false)
const editing = ref<Category | null>(null)
const saving = ref(false)
const form = reactive<{ name: string; icon: string; sort: number; status: number }>({
  name: '',
  icon: '',
  sort: 0,
  status: 1,
})

function resetForm() {
  form.name = ''
  form.icon = ''
  form.sort = 0
  form.status = 1
}

function openCreate() {
  editing.value = null
  resetForm()
  modalOpen.value = true
}

function openEdit(row: Category) {
  editing.value = row
  form.name = row.name
  form.icon = row.icon
  form.sort = row.sort
  form.status = row.status
  modalOpen.value = true
}

async function save() {
  if (!form.name) return
  saving.value = true
  try {
    if (editing.value) {
      await updateResource<Category>('categories', editing.value.id, { ...form })
    } else {
      await createResource<Category>('categories', { ...form })
    }
    modalOpen.value = false
    load()
  } finally {
    saving.value = false
  }
}

const confirmOpen = ref(false)
const confirmMessage = ref('')
const pendingRow = ref<Category | null>(null)

function askDelete(row: Category) {
  pendingRow.value = row
  confirmMessage.value = `确认删除分类「${row.name}」？`
  confirmOpen.value = true
}
async function doDelete(row: Category) {
  await remove(row.id)
}
function confirmDelete() {
  if (pendingRow.value) doDelete(pendingRow.value)
}
</script>
