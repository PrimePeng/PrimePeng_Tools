import { ref, onMounted } from 'vue'
import { listResource, deleteResource } from '@/api/resource'
import type { PageResult } from '@/types'

// 列表页通用逻辑：分页、搜索、删除、刷新。
// extra: 可选的附加查询参数（如状态筛选），返回的对象会合并进每次请求。
export function useList<T>(path: string, extra?: () => Record<string, unknown>) {
  const list = ref<T[]>([])
  const total = ref(0)
  const page = ref(1)
  const pageSize = ref(10)
  const keyword = ref('')
  const loading = ref(false)

  async function load() {
    loading.value = true
    try {
      const res = await listResource<T>(path, {
        page: page.value,
        pageSize: pageSize.value,
        keyword: keyword.value,
        ...(extra ? extra() : {}),
      })
      list.value = res.list
      total.value = res.total
    } finally {
      loading.value = false
    }
  }

  function changePage(p: number) {
    page.value = p
    load()
  }

  function search() {
    page.value = 1
    load()
  }

  function remove(id: number) {
    return deleteResource(path, id).then(() => load())
  }

  onMounted(load)

  return { list, total, page, pageSize, keyword, loading, load, changePage, search, remove }
}
