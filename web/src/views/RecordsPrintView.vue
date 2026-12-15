<template>
  <div class="min-h-screen bg-white text-slate-900 print-page">
    <div class="no-print sticky top-0 z-10 border-b border-slate-200 bg-white/95 px-5 py-3 flex items-center justify-between gap-3">
      <div>
        <h1 class="text-lg font-bold">搜集记录打印</h1>
        <p class="text-xs text-slate-500">{{ filterSummary }}</p>
      </div>
      <div class="flex items-center gap-2">
        <button class="px-4 py-2 rounded-xl border border-slate-300 text-sm hover:bg-slate-50" @click="load">刷新</button>
        <button class="px-4 py-2 rounded-xl bg-slate-900 text-white text-sm hover:bg-slate-800" @click="printPage">打印 / 另存为 PDF</button>
      </div>
    </div>

    <main class="px-5 py-6">
      <div v-if="loading" class="py-20 text-center text-sm text-slate-500">正在加载打印数据…</div>
      <div v-else-if="error" class="py-20 text-center text-sm text-red-600">{{ error }}</div>
      <template v-else>
        <header class="mb-5">
          <h2 class="text-xl font-bold">搜集记录汇总</h2>
          <p class="text-xs text-slate-500 mt-1">{{ filterSummary }} · 共 {{ items.length }} 条 · 导出时间 {{ exportedAt }}</p>
        </header>

        <div class="overflow-x-auto">
          <table class="w-full border-collapse text-[11px]">
            <thead>
              <tr class="bg-slate-100">
                <th class="border border-slate-300 px-2 py-1.5 text-left w-10">序号</th>
                <th class="border border-slate-300 px-2 py-1.5 text-left">搜集名称</th>
                <th class="border border-slate-300 px-2 py-1.5 text-left w-16">状态</th>
                <th class="border border-slate-300 px-2 py-1.5 text-left w-32">提交时间</th>
                <th v-for="col in columns" :key="col.key" class="border border-slate-300 px-2 py-1.5 text-left">{{ col.label }}</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="(item, index) in items" :key="item.id">
                <td class="border border-slate-300 px-2 py-1.5 text-center">{{ index + 1 }}</td>
                <td class="border border-slate-300 px-2 py-1.5">{{ item.collection_title }}</td>
                <td class="border border-slate-300 px-2 py-1.5">{{ statusLabel(item.status) }}</td>
                <td class="border border-slate-300 px-2 py-1.5 whitespace-nowrap">{{ formatTime(item.submitted_at) }}</td>
                <td v-for="col in columns" :key="col.key" class="border border-slate-300 px-2 py-1.5 align-top whitespace-pre-wrap break-all">{{ cellValue(item, col) || '—' }}</td>
              </tr>
              <tr v-if="!items.length">
                <td :colspan="4 + columns.length" class="border border-slate-300 px-3 py-10 text-center text-slate-500">暂无符合条件的记录</td>
              </tr>
            </tbody>
          </table>
        </div>
      </template>
    </main>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useRoute } from 'vue-router'
import {
  exportRecordsData, listCollections, RECORD_STATUS_LABELS,
  type Collection, type CollectField, type RecordStatus,
  type RecordSortField, type RecordSortOrder,
} from '../api/collect'
import { printCellValue } from '../utils/print'
import { formatDateTime } from '../utils/datetime'

interface PrintItem {
  id: number
  collection_id: number
  collection_title: string
  status: RecordStatus
  values: Record<string, unknown>
  fields: CollectField[]
  submitted_at: string
  updated_at: string
}

interface PrintColumn {
  key: string
  collectionId: number
  fieldKey: string
  label: string
}

const route = useRoute()
const items = ref<PrintItem[]>([])
const collections = ref<Collection[]>([])
const loading = ref(true)
const error = ref('')
const exportedAt = ref('')

const collectionId = computed(() => String(route.query.collection_id || ''))
const status = computed(() => String(route.query.status || '') as RecordStatus | '')
const q = computed(() => String(route.query.q || ''))
// 打印跟随列表的排序，保证「看到的顺序」与「打出来的顺序」一致
const sort = computed(() => String(route.query.sort || 'submitted') as RecordSortField)
const order = computed(() => String(route.query.order || 'desc') as RecordSortOrder)

const columns = computed<PrintColumn[]>(() => {
  const map = new Map<string, PrintColumn>()
  const multipleCollections = new Set(items.value.map((item) => item.collection_id)).size > 1
  for (const item of items.value) {
    for (const field of item.fields || []) {
      const key = `${item.collection_id}:${field.key}`
      if (!map.has(key)) {
        map.set(key, {
          key,
          collectionId: item.collection_id,
          fieldKey: field.key,
          label: multipleCollections ? `${item.collection_title} · ${field.label}` : field.label,
        })
      }
    }
  }
  return [...map.values()]
})

const filterSummary = computed(() => {
  const parts = ['全部搜集表单']
  if (collectionId.value) {
    const title = collections.value.find((item) => String(item.id) === collectionId.value)?.title
      || items.value.find((item) => String(item.collection_id) === collectionId.value)?.collection_title
    parts[0] = title ? `搜集表单：${title}` : `搜集表单 #${collectionId.value}`
  }
  parts.push(status.value ? `状态：${RECORD_STATUS_LABELS[status.value]}` : '状态：全部')
  if (q.value) parts.push(`搜索：${q.value}`)
  return parts.join(' · ')
})

function statusLabel(value: RecordStatus) {
  return RECORD_STATUS_LABELS[value] || value
}

function formatTime(value: string) {
  return formatDateTime(value)
}

function cellValue(item: PrintItem, col: PrintColumn): string {
  return printCellValue(item, col)
}

function printPage() {
  window.print()
}

async function load() {
  loading.value = true
  error.value = ''
  try {
    const [res, collRes] = await Promise.all([
      exportRecordsData({
        ...(collectionId.value ? { collection_id: collectionId.value } : {}),
        ...(status.value ? { status: status.value } : {}),
        ...(q.value ? { q: q.value } : {}),
        sort: sort.value,
        order: order.value,
      }),
      listCollections(),
    ])
    if (collRes.data?.code === 0) collections.value = collRes.data.data.items || []
    // 导出接口返回的是文件内容本身（不是统一 JSON 信封），HTTP 非 2xx 会走 catch。
    items.value = res.data?.items || []
    exportedAt.value = formatDateTime(new Date())
  } catch {
    error.value = '加载打印数据失败，请重试'
  } finally {
    loading.value = false
  }
}

onMounted(load)
</script>

<style>
@page {
  size: A4 landscape;
  margin: 12mm;
}

@media print {
  .no-print {
    display: none !important;
  }
  .print-page {
    background: #fff !important;
  }
  .print-page main {
    padding: 0 !important;
  }
  .print-page table {
    font-size: 10px;
  }
  .print-page th,
  .print-page td {
    border-color: #94a3b8 !important;
    padding: 4px 6px !important;
  }
  .print-page thead {
    display: table-header-group;
  }
  .print-page tr {
    break-inside: avoid;
  }
}
</style>
