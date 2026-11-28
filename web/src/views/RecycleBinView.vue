<template>
  <div class="page-container animate-fade-in">
    <PageHeader title="回收站" description="已删除的搜集表单和记录可在这里恢复或彻底删除。">
      <template #actions>
        <button class="btn-secondary" @click="load">刷新</button>
      </template>
    </PageHeader>

    <div v-if="error" class="mb-4 rounded-xl bg-red-50 dark:bg-red-500/10 border border-red-200 dark:border-red-500/30 text-red-700 dark:text-red-300 text-sm px-4 py-3">
      {{ error }}
    </div>

    <div class="surface rounded-2xl px-4 py-3 flex flex-wrap items-center gap-2 text-sm">
      <span class="text-muted-foreground">保留策略：</span>
      <span class="font-semibold text-foreground">{{ retentionText }}</span>
      <span class="flex-1"></span>
      <span class="text-muted-foreground">共 {{ total }} 项已删除数据</span>
    </div>

    <div class="mt-4 flex flex-wrap gap-2">
      <button v-for="tab in tabs" :key="tab.value" class="btn-secondary !min-h-9 text-xs" :class="type === tab.value ? '!border-brand-500 !bg-brand-500/10 !text-brand-700 dark:!text-brand-300' : ''" @click="changeType(tab.value)">
        {{ tab.label }}
      </button>
    </div>

    <div class="surface rounded-2xl mt-4 overflow-hidden">
      <div v-if="loading && !items.length" class="p-4 space-y-2" aria-hidden="true">
        <div v-for="n in 6" :key="n" class="h-14 animate-pulse rounded-xl bg-muted"></div>
      </div>
      <div v-else-if="!items.length" class="py-16 text-center px-4">
        <p class="text-sm font-semibold text-foreground">回收站是空的</p>
        <p class="text-xs text-muted-foreground mt-1">删除的搜集表单或记录会出现在这里</p>
      </div>
      <template v-else>
        <div class="hidden md:block overflow-x-auto">
          <table class="w-full text-sm">
            <thead>
              <tr class="text-left text-xs text-muted-foreground border-b border-border">
                <th class="px-4 py-3 font-medium">类型</th>
                <th class="px-4 py-3 font-medium">名称</th>
                <th class="px-4 py-3 font-medium">说明</th>
                <th class="px-4 py-3 font-medium">删除时间</th>
                <th class="px-4 py-3 font-medium text-right">操作</th>
              </tr>
            </thead>
            <tbody class="divide-y divide-border">
              <tr v-for="item in items" :key="`${item.type}-${item.id}`" class="hover:bg-muted/50">
                <td class="px-4 py-3"><span class="badge" :class="item.type === 'collection' ? 'bg-brand-50 dark:bg-brand-500/15 text-brand-700 dark:text-brand-300' : 'bg-muted text-muted-foreground'">{{ typeLabel(item.type) }}</span></td>
                <td class="px-4 py-3 max-w-72 truncate font-medium text-foreground" :title="item.title">{{ item.title }}</td>
                <td class="px-4 py-3 max-w-80 truncate text-muted-foreground" :title="item.subtitle">{{ item.subtitle || '—' }}</td>
                <td class="px-4 py-3 text-muted-foreground whitespace-nowrap">{{ formatTime(item.deleted_at) }}</td>
                <td class="px-4 py-3 text-right whitespace-nowrap">
                  <button class="text-emerald-600 dark:text-emerald-400 hover:underline mr-4" :disabled="busy" @click="restore(item)">恢复</button>
                  <button class="text-red-500 hover:underline" :disabled="busy" @click="askDelete(item)">彻底删除</button>
                </td>
              </tr>
            </tbody>
          </table>
        </div>

        <div class="md:hidden divide-y divide-border">
          <div v-for="item in items" :key="`${item.type}-${item.id}`" class="px-3 py-2.5 space-y-1.5">
            <div class="flex items-center gap-2 min-w-0">
              <span class="badge shrink-0" :class="item.type === 'collection' ? 'bg-brand-50 dark:bg-brand-500/15 text-brand-700 dark:text-brand-300' : 'bg-muted text-muted-foreground'">{{ typeLabel(item.type) }}</span>
              <span class="min-w-0 flex-1 truncate text-sm font-semibold text-foreground">{{ item.title }}</span>
            </div>
            <p v-if="item.subtitle" class="text-xs text-muted-foreground break-all">{{ item.subtitle }}</p>
            <div class="flex items-center gap-3 text-xs text-muted-foreground">
              <span>{{ formatTime(item.deleted_at) }}</span>
              <span class="flex-1"></span>
              <button class="min-h-8 text-emerald-600 dark:text-emerald-400" :disabled="busy" @click="restore(item)">恢复</button>
              <button class="min-h-8 text-red-500" :disabled="busy" @click="askDelete(item)">彻底删除</button>
            </div>
          </div>
        </div>

        <div v-if="total > pageSize" class="flex items-center justify-between px-4 py-3 text-sm text-muted-foreground border-t border-border">
          <span>共 {{ total }} 项</span>
          <div class="flex items-center gap-2">
            <button class="btn-secondary !px-3 !py-1" :disabled="page <= 1" @click="page--; load()">上一页</button>
            <span class="px-2">第 {{ page }} 页</span>
            <button class="btn-secondary !px-3 !py-1" :disabled="page * pageSize >= total" @click="page++; load()">下一页</button>
          </div>
        </div>
      </template>
    </div>

    <ConfirmDialog v-model="confirmVisible" title="彻底删除" message="彻底删除后无法恢复，相关附件也会一并删除。确定继续吗？" @confirm="confirmDelete" />
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import PageHeader from '../components/PageHeader.vue'
import ConfirmDialog from '../components/ConfirmDialog.vue'
import { formatDateTime } from '../utils/datetime'
import {
  listRecycleBin,
  restoreRecycleItem,
  deleteRecycleItem,
  type RecycleItem,
  type RecycleItemType,
} from '../api/collect'

const tabs: { label: string; value: RecycleItemType | 'all' }[] = [
  { label: '全部', value: 'all' },
  { label: '搜集表单', value: 'collection' },
  { label: '搜集记录', value: 'record' },
]

const items = ref<RecycleItem[]>([])
const total = ref(0)
const page = ref(1)
const pageSize = 20
const type = ref<RecycleItemType | 'all'>('all')
const retentionDays = ref(30)
const loading = ref(false)
const busy = ref(false)
const error = ref('')
const confirmVisible = ref(false)
const removing = ref<RecycleItem | null>(null)

const retentionText = computed(() => retentionDays.value === 0 ? '永久保留' : `保留 ${retentionDays.value} 天后自动清理`)

function typeLabel(value: RecycleItemType) {
  return value === 'collection' ? '搜集表单' : '搜集记录'
}

function formatTime(value: string) {
  return formatDateTime(value)
}

async function load() {
  loading.value = true
  error.value = ''
  try {
    const res = await listRecycleBin({ type: type.value, page: page.value, pageSize })
    if (res.data?.code === 0) {
      items.value = res.data.data.items || []
      total.value = res.data.data.total || 0
      retentionDays.value = res.data.data.retention_days ?? 30
    } else {
      error.value = res.data?.message || '加载回收站失败'
    }
  } catch {
    error.value = '加载回收站失败，请重试'
  } finally {
    loading.value = false
  }
}

function changeType(next: RecycleItemType | 'all') {
  type.value = next
  page.value = 1
  load()
}

async function restore(item: RecycleItem) {
  if (busy.value) return
  busy.value = true
  error.value = ''
  try {
    const res = await restoreRecycleItem(item.type, item.id)
    if (res.data?.code === 0) await load()
    else error.value = res.data?.message || '恢复失败'
  } catch {
    error.value = '恢复失败，请重试'
  } finally {
    busy.value = false
  }
}

function askDelete(item: RecycleItem) {
  removing.value = item
  confirmVisible.value = true
}

async function confirmDelete() {
  if (!removing.value) return
  busy.value = true
  error.value = ''
  try {
    const res = await deleteRecycleItem(removing.value.type, removing.value.id)
    confirmVisible.value = false
    if (res.data?.code === 0) await load()
    else error.value = res.data?.message || '彻底删除失败'
  } catch {
    error.value = '彻底删除失败，请重试'
  } finally {
    busy.value = false
  }
}

onMounted(load)
</script>
