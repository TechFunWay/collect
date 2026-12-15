<template>
  <div :class="selected.size ? 'pb-20 md:pb-0' : ''">
    <div v-if="selected.size" class="mt-4 hidden md:flex rounded-2xl border border-brand-500/30 bg-brand-500/10 px-4 py-3 flex-wrap items-center gap-2">
      <span class="text-sm font-semibold text-foreground">已选 {{ selected.size }} 条</span>
      <span class="flex-1"></span>
      <!-- 批量按钮与列表里的单个按钮同一套配色，避免看的人要重新对一遍颜色。 -->
      <button class="btn-secondary !min-h-9 text-xs text-emerald-600 dark:text-emerald-400" :disabled="batchBusy" @click="emit('batch-valid', [...selected])">批量设为有效</button>
      <button class="btn-secondary !min-h-9 text-xs text-red-500" :disabled="batchBusy" @click="emit('batch-reject', [...selected])">批量驳回</button>
      <button class="btn-secondary !min-h-9 text-xs text-red-500" :disabled="batchBusy" @click="emit('batch-delete', [...selected])">批量删除</button>
      <button class="min-h-9 px-2 text-xs text-muted-foreground hover:text-foreground" @click="emit('clear-selection')">取消选择</button>
    </div>

    <div class="surface rounded-2xl mt-4 overflow-hidden">
      <div v-if="loading && !records.length" class="p-4 space-y-2" aria-hidden="true">
        <div v-for="n in 6" :key="n" class="h-12 animate-pulse rounded-xl bg-muted"></div>
      </div>
      <div v-else-if="!records.length" class="py-16 text-center px-4">
        <p class="text-sm font-semibold text-foreground">暂无符合条件的搜集记录</p>
        <p class="text-xs text-muted-foreground mt-1">可以调整搜集表单、状态或搜索条件后再试</p>
      </div>
      <template v-else>
        <div class="hidden md:block overflow-x-auto">
          <table class="w-full text-sm">
            <thead>
              <tr class="text-left text-xs text-muted-foreground border-b border-border">
                <th class="px-4 py-3 w-10">
                  <input type="checkbox" :checked="allSelected" @change="toggleAll" aria-label="全选本页" />
                </th>
                <th v-if="showCollection" class="px-4 py-3 font-medium">
                  <button type="button" class="inline-flex items-center gap-1 hover:text-foreground transition-colors" @click="toggleSort('collection')">
                    搜集名称
                    <SortArrow :active="sortField === 'collection'" :desc="sortOrder === 'desc'" />
                  </button>
                </th>
                <th class="px-4 py-3 font-medium">记录摘要</th>
                <th class="px-4 py-3 font-medium">
                  <button type="button" class="inline-flex items-center gap-1 hover:text-foreground transition-colors" @click="toggleSort('status')">
                    状态
                    <SortArrow :active="sortField === 'status'" :desc="sortOrder === 'desc'" />
                  </button>
                </th>
                <th class="px-4 py-3 font-medium">
                  <button type="button" class="inline-flex items-center gap-1 hover:text-foreground transition-colors" @click="toggleSort('submitted')">
                    提交时间
                    <SortArrow :active="sortField === 'submitted'" :desc="sortOrder === 'desc'" />
                  </button>
                </th>
                <th class="px-4 py-3 font-medium text-right">操作</th>
              </tr>
            </thead>
            <tbody class="divide-y divide-border">
              <tr v-for="r in records" :key="r.id" class="hover:bg-muted/50">
                <td class="px-4 py-3"><input v-model="selectedProxy" type="checkbox" :value="r.id" :aria-label="`选择记录 ${r.id}`" /></td>
                <td v-if="showCollection" class="px-4 py-3 max-w-52 truncate font-medium text-foreground" :title="r.collection_title">{{ r.collection_title }}</td>
                <td class="px-4 py-3 max-w-80 truncate text-muted-foreground" :title="summary(r)">{{ summary(r) || '—' }}</td>
                <td class="px-4 py-3"><span class="badge" :class="statusClass(r.status)">{{ statusLabel(r.status) }}</span></td>
                <td class="px-4 py-3 text-muted-foreground whitespace-nowrap">{{ formatTime(r.submitted_at) }}</td>
                <td class="px-4 py-3 text-right whitespace-nowrap">
                  <button class="text-brand-600 dark:text-brand-400 hover:underline mr-3" @click="emit('detail', r)">详情</button>
                  <button v-if="r.status !== 'valid'" class="text-emerald-600 dark:text-emerald-400 hover:underline mr-3" :disabled="batchBusy" @click="emit('valid', r.id)">有效</button>
                  <button v-if="r.status !== 'invalid'" class="text-red-500 hover:underline mr-3" :disabled="batchBusy" @click="emit('reject', r.id)">驳回</button>
                  <button class="text-red-500 hover:underline" @click="emit('delete', r)">删除</button>
                </td>
              </tr>
            </tbody>
          </table>
        </div>

        <div class="md:hidden divide-y divide-border">
          <div v-for="r in records" :key="r.id" class="px-3 py-2.5 space-y-1.5">
            <div class="flex items-center gap-2 min-w-0">
              <input v-model="selectedProxy" type="checkbox" :value="r.id" :aria-label="`选择记录 ${r.id}`" />
              <span v-if="showCollection" class="min-w-0 flex-1 truncate text-sm font-semibold text-foreground">{{ r.collection_title }}</span>
              <span v-else class="min-w-0 flex-1 truncate text-sm font-semibold text-foreground">{{ summary(r) || '—' }}</span>
              <span class="badge shrink-0" :class="statusClass(r.status)">{{ statusLabel(r.status) }}</span>
            </div>
            <p v-if="showCollection" class="text-sm text-muted-foreground break-all">{{ summary(r) || '—' }}</p>
            <div class="flex items-center gap-2 text-[11px] text-muted-foreground">
              <span>{{ formatTime(r.submitted_at) }}</span>
              <span class="flex-1"></span>
              <button class="min-h-8 text-brand-600 dark:text-brand-400" @click="emit('detail', r)">详情</button>
              <button v-if="r.status !== 'valid'" class="min-h-8 text-emerald-600 dark:text-emerald-400" :disabled="batchBusy" @click="emit('valid', r.id)">有效</button>
              <button v-if="r.status !== 'invalid'" class="min-h-8 text-red-500" :disabled="batchBusy" @click="emit('reject', r.id)">驳回</button>
              <button class="min-h-8 text-red-500" @click="emit('delete', r)">删除</button>
            </div>
          </div>
        </div>

        <div v-if="total > pageSize" class="flex items-center justify-between px-4 py-3 text-sm text-muted-foreground border-t border-border">
          <span>共 {{ total }} 条</span>
          <div class="flex items-center gap-2">
            <button class="btn-secondary !px-3 !py-1" :disabled="page <= 1" @click="emit('page-change', page - 1)">上一页</button>
            <span class="px-2">第 {{ page }} 页</span>
            <button class="btn-secondary !px-3 !py-1" :disabled="page * pageSize >= total" @click="emit('page-change', page + 1)">下一页</button>
          </div>
        </div>
      </template>
    </div>

    <div v-if="selected.size" class="md:hidden fixed inset-x-0 bottom-0 z-40 border-t border-border bg-surface/95 px-3 pt-2 pb-[calc(8px+env(safe-area-inset-bottom))] shadow-card">
      <div class="flex items-center gap-1.5">
        <span class="shrink-0 text-xs font-semibold text-foreground">已选 {{ selected.size }} 条</span>
        <button class="btn-secondary flex-1 !min-h-10 !px-1.5 text-[11px] text-emerald-600 dark:text-emerald-400" :disabled="batchBusy" @click="emit('batch-valid', [...selected])">有效</button>
        <button class="btn-secondary flex-1 !min-h-10 !px-1.5 text-[11px] text-red-500" :disabled="batchBusy" @click="emit('batch-reject', [...selected])">驳回</button>
        <button class="btn-secondary flex-1 !min-h-10 !px-1.5 text-[11px] text-red-500" :disabled="batchBusy" @click="emit('batch-delete', [...selected])">删除</button>
        <button class="min-h-10 px-1 text-[11px] text-muted-foreground" @click="emit('clear-selection')">取消</button>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import SortArrow from './SortArrow.vue'
import { formatDateTime } from '../../utils/datetime'
import {
  RECORD_STATUS_LABELS,
  type CollectField,
  type RecordItem,
  type RecordStatus,
  type RecordSortField,
  type RecordSortOrder,
} from '../../api/collect'

const props = withDefaults(defineProps<{
  records: RecordItem[]
  loading?: boolean
  selected: Set<number>
  batchBusy?: boolean
  page?: number
  pageSize?: number
  total?: number
  showCollection?: boolean
  /** 当前排序字段与方向，用于表头高亮 */
  sortField?: RecordSortField
  sortOrder?: RecordSortOrder
}>(), {
  loading: false,
  batchBusy: false,
  page: 1,
  pageSize: 20,
  total: 0,
  showCollection: true,
  sortField: 'submitted',
  sortOrder: 'desc',
})

// 表头点击排序：点当前排序列切方向，点别的列换字段并回到降序（最新/最大在前最符合直觉）
function toggleSort(field: RecordSortField) {
  const sameField = props.sortField === field
  const nextOrder: RecordSortOrder = sameField && props.sortOrder === 'desc' ? 'asc' : 'desc'
  emit('sort', field, nextOrder)
}

const emit = defineEmits<{
  'update:selected': [value: Set<number>]
  detail: [record: RecordItem]
  valid: [id: number]
  reject: [id: number]
  delete: [record: RecordItem]
  'batch-valid': [ids: number[]]
  'batch-reject': [ids: number[]]
  /** 点表头排序：field 为要排的列，再次点击同一列则切方向 */
  sort: [field: RecordSortField, order: RecordSortOrder]
  'batch-delete': [ids: number[]]
  'clear-selection': []
  'page-change': [page: number]
}>()

const selectedProxy = computed({
  get: () => props.selected,
  set: (value: Set<number>) => emit('update:selected', value),
})

const allSelected = computed(() => props.records.length > 0 && props.records.every((r) => props.selected.has(r.id)))

function toggleAll() {
  if (allSelected.value) emit('update:selected', new Set())
  else emit('update:selected', new Set(props.records.map((r) => r.id)))
}

function statusLabel(value: RecordStatus) {
  return RECORD_STATUS_LABELS[value] || value
}

function statusClass(value: RecordStatus) {
  if (value === 'valid') return 'bg-emerald-50 dark:bg-emerald-500/10 text-emerald-700 dark:text-emerald-400'
  if (value === 'invalid') return 'bg-red-50 dark:bg-red-500/10 text-red-600 dark:text-red-400'
  return 'bg-amber-50 dark:bg-amber-500/10 text-amber-700 dark:text-amber-400'
}

function fieldValue(r: RecordItem, f: CollectField): string {
  const v = r.values?.[f.key]
  if (v === undefined || v === null) return ''
  if (Array.isArray(v)) {
    if (f.type === 'file') return v.map((x) => (x as { name?: string }).name || '').filter(Boolean).join('；')
    return v.map((x) => String(x)).join('、')
  }
  return String(v)
}

function summary(r: RecordItem): string {
  const fields = (r.fields || []).filter((f) => f.type !== 'file').slice(0, 2)
  if (fields.length) {
    return fields
      .map((f) => `${f.label}：${fieldValue(r, f)}`)
      .filter((s) => !s.endsWith('：'))
      .join('　')
  }
  return r.dedup_value || ''
}

function formatTime(s: string | null) {
  return formatDateTime(s)
}
</script>
