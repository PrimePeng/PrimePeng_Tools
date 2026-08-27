<template>
<div class="page-wrap">
  <PageView :title="'用户管理'" :subtitle="`共 ${total} 个用户`">
    <div class="overview-row">
      <StatCard :value="total" label="用户总数" icon="user" accent="#2b5cfe" soft="#e8eefe" />
      <StatCard :value="enabledCount" label="正常" icon="check" accent="#34c77b" soft="#e6f8ef" />
      <StatCard :value="disabledCount" label="已禁用" icon="lock" accent="#af52de" soft="#f3e8fb" />
      <StatCard :value="list.length" label="当前页" icon="file" accent="#ff9933" soft="#fff4e5" />
    </div>

    <div class="filter-row">
      <div class="filter-left">
        <div class="search-input">
          <AppIcon name="search" :size="14" />
          <input v-model="keyword" placeholder="搜索昵称 / 手机号" @keyup.enter="search" />
        </div>
      </div>
    </div>

    <BaseTable :columns="columns" :rows="rows">
      <template #cell-nickname="{ row }">
        <div style="display: flex; align-items: center; gap: 10px">
          <span class="avatar">{{ (row.nickname || '?').charAt(0) }}</span>
          <span>{{ row.nickname || '匿名用户' }}</span>
        </div>
      </template>
      <template #cell-status="{ row }">
        <StatusTag :text="row.status === 1 ? '正常' : '已禁用'" :color="row.status === 1 ? 'green' : 'gray'" />
      </template>
      <template #actions="{ row }">
        <span class="btn-link" @click="toggleStatus(row)">
          {{ row.status === 1 ? '禁用' : '启用' }}
        </span>
        <span class="btn-danger" @click="askDelete(row)">删除</span>
      </template>
    </BaseTable>

    <Pagination :total="total" :page="page" :page-size="pageSize" @change="changePage" />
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
import { ref, computed } from 'vue'
import BaseTable from '@/components/BaseTable.vue'
import Pagination from '@/components/Pagination.vue'
import StatusTag from '@/components/StatusTag.vue'
import AppIcon from '@/components/AppIcon.vue'
import PageView from '@/components/PageView.vue'
import ConfirmDialog from '@/components/ConfirmDialog.vue'
import StatCard from '@/components/StatCard.vue'
import { useList } from '@/composables/useList'
import { updateResource, deleteResource } from '@/api/resource'
import type { AppUser } from '@/types'

const { list, total, page, pageSize, keyword, changePage, search, load } = useList<AppUser>('users')

const rows = computed(() => list.value.map((u) => ({ ...u })))
const enabledCount = computed(() => list.value.filter((u) => u.status === 1).length)
const disabledCount = computed(() => list.value.filter((u) => u.status === 0).length)

const columns = [
  { key: 'id', title: 'ID', width: 70 },
  { key: 'nickname', title: '昵称' },
  { key: 'phone', title: '手机号', width: 140 },
  { key: 'openid', title: 'OpenID' },
  { key: 'createdAt', title: '注册时间', width: 180 },
  { key: 'status', title: '状态', width: 110 },
]

async function toggleStatus(row: AppUser) {
  const next = row.status === 1 ? 0 : 1
  await updateResource<AppUser>('users', row.id, { status: next })
  load()
}

const confirmOpen = ref(false)
const confirmMessage = ref('')
const pendingRow = ref<AppUser | null>(null)

function askDelete(row: AppUser) {
  pendingRow.value = row
  confirmMessage.value = `确认删除用户「${row.nickname || row.openid}」？`
  confirmOpen.value = true
}
async function doDelete(row: AppUser) {
  await deleteResource('users', row.id)
  load()
}
function confirmDelete() {
  if (pendingRow.value) doDelete(pendingRow.value)
}
</script>

<style scoped>
.avatar {
  width: 28px;
  height: 28px;
  border-radius: 14px;
  background: var(--primary-light);
  color: var(--primary);
  display: inline-flex;
  align-items: center;
  justify-content: center;
  font-weight: 600;
  font-size: 12px;
}
</style>
