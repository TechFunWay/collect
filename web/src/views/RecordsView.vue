<template>
  <div class="page-container animate-fade-in">
    <PageHeader title="搜集记录" description="按搜集表单和审核状态管理全部提交记录。">
    </PageHeader>

    <div v-if="error || reviewError" class="mb-4 rounded-xl bg-red-50 dark:bg-red-500/10 border border-red-200 dark:border-red-500/30 text-red-700 dark:text-red-300 text-sm px-4 py-3">
      {{ error || reviewError }}
    </div>

    <div class="grid grid-cols-4 gap-2 lg:gap-3">
      <button type="button" class="surface rounded-2xl p-2.5 lg:p-4 min-w-0 text-left transition-all hover:-translate-y-0.5" :class="!status ? 'ring-2 ring-brand-400/60' : ''" @click="filterByStatus('')">
        <p class="text-xs text-muted-foreground whitespace-nowrap">全部记录</p>
        <p class="text-base lg:text-2xl font-display font-extrabold text-brand-600 dark:text-brand-400 mt-0.5 lg:mt-1">{{ allTotal }}</p>
      </button>
      <button type="button" class="surface rounded-2xl p-2.5 lg:p-4 min-w-0 text-left transition-all hover:-translate-y-0.5" :class="status === 'pending' ? 'ring-2 ring-amber-400/60' : ''" @click="filterByStatus('pending')">
        <p class="text-xs text-muted-foreground whitespace-nowrap">待审</p>
        <p class="text-base lg:text-2xl font-display font-extrabold text-amber-600 dark:text-amber-400 mt-0.5 lg:mt-1">{{ statusCounts.pending }}</p>
      </button>
      <button type="button" class="surface rounded-2xl p-2.5 lg:p-4 min-w-0 text-left transition-all hover:-translate-y-0.5" :class="status === 'valid' ? 'ring-2 ring-emerald-400/60' : ''" @click="filterByStatus('valid')">
        <p class="text-xs text-muted-foreground whitespace-nowrap">有效</p>
        <p class="text-base lg:text-2xl font-display font-extrabold text-emerald-600 dark:text-emerald-400 mt-0.5 lg:mt-1">{{ statusCounts.valid }}</p>
      </button>
      <button type="button" class="surface rounded-2xl p-2.5 lg:p-4 min-w-0 text-left transition-all hover:-translate-y-0.5" :class="status === 'invalid' ? 'ring-2 ring-red-400/60' : ''" @click="filterByStatus('invalid')">
        <p class="text-xs text-muted-foreground whitespace-nowrap">无效</p>
        <p class="text-base lg:text-2xl font-display font-extrabold text-red-600 dark:text-red-400 mt-0.5 lg:mt-1">{{ statusCounts.invalid }}</p>
      </button>
    </div>

    <div class="surface rounded-2xl mt-4 p-4">
      <div class="flex items-center gap-2 md:hidden">
        <button
          type="button"
          class="flex flex-1 items-center justify-between gap-2 rounded-xl border border-border px-3 py-2.5 text-left"
          @click="filtersExpanded = !filtersExpanded"
        >
          <span class="text-sm font-semibold text-foreground">筛选条件</span>
          <span class="flex items-center gap-2 text-xs text-muted-foreground">
            <span v-if="activeFilterCount">已选 {{ activeFilterCount }} 项</span>
            <span>{{ filtersExpanded ? '收起' : '展开' }}</span>
            <svg class="w-4 h-4 transition-transform" :class="filtersExpanded ? 'rotate-180' : ''" fill="none" stroke="currentColor" viewBox="0 0 24 24"><path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M19 9l-7 7-7-7"/></svg>
          </span>
        </button>
        <button class="btn-secondary !px-3" @click="refresh">刷新</button>
      </div>
      <div
        class="mt-3 md:mt-0 grid-cols-1 md:grid-cols-[minmax(0,1fr)_160px_minmax(0,1fr)_auto] gap-3 items-end"
        :class="filtersExpanded ? 'grid' : 'hidden md:grid'"
      >
        <div>
          <label class="block text-xs font-medium text-muted-foreground mb-1.5">搜集表单</label>
          <select v-model="collectionId" class="input-field w-full" @change="applyFilters">
            <option value="">全部搜集</option>
            <option v-for="coll in collections" :key="coll.id" :value="String(coll.id)">{{ coll.title }}</option>
          </select>
        </div>
        <div>
          <label class="block text-xs font-medium text-muted-foreground mb-1.5">审核状态</label>
          <select v-model="status" class="input-field w-full" @change="applyFilters">
            <option value="">全部状态</option>
            <option v-for="(label, value) in RECORD_STATUS_LABELS" :key="value" :value="value">{{ label }}</option>
          </select>
        </div>
        <div>
          <label class="block text-xs font-medium text-muted-foreground mb-1.5">搜索记录</label>
          <input v-model="searchQuery" type="search" class="input-field w-full" placeholder="姓名、手机号或任意填写内容" @input="onSearchInput" />
        </div>
        <button class="btn-secondary hidden md:block md:mb-0.5" @click="refresh">刷新</button>
      </div>

      <!-- 导出与打印按当前筛选条件出数据，所以放在筛选表单正下方。 -->
      <div class="mt-3 pt-3 border-t border-border flex flex-wrap items-center gap-1.5">
        <span class="text-xs text-muted-foreground mr-1">按当前筛选条件：</span>
        <button class="btn-secondary !min-h-8 !px-2.5 text-xs" :disabled="exporting" @click="exportRecords('csv')">导出 CSV</button>
        <button class="btn-secondary !min-h-8 !px-2.5 text-xs" :disabled="exporting" @click="exportRecords('json')">导出 JSON</button>
        <button class="btn-secondary !min-h-8 !px-2.5 text-xs" :disabled="excelExporting" @click="exportExcel">导出 Excel</button>
        <button class="btn-secondary !min-h-8 !px-2.5 text-xs" @click="printRecords">打印</button>
      </div>
    </div>

    <RecordList
      :records="records"
      :loading="loading"
      v-model:selected="selected"
      :batch-busy="batchBusy"
      :page="page"
      :page-size="pageSize"
      :total="total"
      @detail="showDetail"
      @valid="onValid"
      @reject="onReject"
      @delete="removeResponse"
      @batch-valid="onBatchValid"
      @batch-reject="onBatchReject"
      @batch-delete="onBatchDelete"
      @clear-selection="selected.clear()"
      @page-change="onPageChange"
    />

    <Modal v-model="detailVisible" title="搜集记录详情">
      <div v-if="detail" class="space-y-4">
        <div class="flex items-start justify-between gap-3">
          <div class="min-w-0">
            <p class="text-xs text-muted-foreground">搜集名称</p>
            <p class="font-semibold text-foreground break-all">{{ detail.collection_title }}</p>
          </div>
          <span class="badge shrink-0" :class="statusClass(detail.status)">{{ statusLabel(detail.status) }}</span>
        </div>
        <div v-if="detail.status === 'invalid' && detail.review_note" class="rounded-xl bg-red-50 dark:bg-red-500/10 border border-red-200 dark:border-red-500/30 px-4 py-3">
          <p class="text-xs font-semibold text-red-600 dark:text-red-400 mb-1">驳回说明</p>
          <p class="text-sm text-red-700 dark:text-red-300 whitespace-pre-wrap break-all">{{ detail.review_note }}</p>
        </div>
        <div class="flex flex-wrap gap-2">
          <button v-if="detail.status !== 'pending'" class="btn-secondary !min-h-9 text-xs" :disabled="batchBusy" @click="setStatuses([detail.id], 'pending')">重置为待审</button>
          <button v-if="detail.status !== 'valid'" class="btn-secondary !min-h-9 text-xs text-emerald-600 dark:text-emerald-400" :disabled="batchBusy" @click="setStatuses([detail.id], 'valid')">有效</button>
          <button v-if="detail.status !== 'invalid'" class="btn-secondary !min-h-9 text-xs text-red-600 dark:text-red-400" :disabled="batchBusy" @click="openReject([detail.id])">驳回</button>
          <button class="btn-secondary !min-h-9 text-xs text-red-600 dark:text-red-400" @click="detailVisible = false; removeResponse(detail)">删除</button>
        </div>
        <div v-for="f in detail.fields" :key="f.key" class="text-sm">
          <p class="text-muted-foreground text-xs mb-1">{{ f.label }}</p>
          <p class="text-foreground whitespace-pre-wrap break-all">{{ fieldValue(detail, f) || '—' }}</p>
        </div>
        <div v-if="detail.attachments.length" class="pt-3 border-t border-border">
          <p class="text-muted-foreground text-xs mb-2">附件（点击下载）</p>
          <div class="space-y-1.5">
            <a v-for="a in detail.attachments" :key="a.id" :href="attachmentDownloadUrl(a.id)" class="flex items-center justify-between rounded-xl bg-muted px-3 py-2 text-sm hover:bg-border/60 transition-colors">
              <span class="truncate text-foreground">{{ a.name }}</span>
              <span class="shrink-0 text-xs text-muted-foreground ml-2">{{ formatSize(a.size) }}</span>
            </a>
          </div>
        </div>
        <div class="pt-3 border-t border-border text-xs text-muted-foreground space-y-1">
          <p>记录编号：{{ detail.id }} · 修改码：<span class="font-mono font-bold text-foreground">{{ detail.edit_code }}</span></p>
          <p>提交时间：{{ formatTime(detail.submitted_at) }} · 修改于 {{ formatTime(detail.updated_at) }}</p>
          <p>来源 IP：{{ detail.submitter_ip || '—' }}</p>
        </div>
      </div>
    </Modal>

    <Modal v-model="rejectVisible" title="驳回搜集记录">
      <div class="space-y-4">
        <p class="text-sm text-muted-foreground">将驳回选中的 {{ rejectIds.length }} 条记录。请填写驳回说明，提交人再次打开修改页时会看到。</p>
        <div>
          <label class="block text-sm font-medium text-foreground mb-1.5">驳回说明 <span class="text-red-500">*</span></label>
          <textarea v-model="rejectNote" class="input-field w-full min-h-28" maxlength="1000" placeholder="请说明需要修改或补充的内容"></textarea>
        </div>
        <p v-if="rejectError" class="text-sm text-red-500">{{ rejectError }}</p>
        <div class="flex justify-end gap-2">
          <button class="btn-secondary" @click="rejectVisible = false">取消</button>
          <button class="btn-brand" :disabled="batchBusy" @click="confirmReject">确认驳回</button>
        </div>
      </div>
    </Modal>

    <ConfirmDialog v-model="confirmVisible" title="删除搜集记录" message="确定删除这条记录吗？删除后可在回收站恢复。" @confirm="confirmRemoveResponse" />
    <ConfirmDialog
      v-model="batchDeleteVisible"
      title="批量删除搜集记录"
      :message="`确定删除选中的 ${batchDeleteIds.length} 条记录吗？删除后可在回收站恢复。`"
      @confirm="confirmBatchDelete"
    />
  </div>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import PageHeader from '../components/PageHeader.vue'
import Modal from '../components/Modal.vue'
import ConfirmDialog from '../components/ConfirmDialog.vue'
import RecordList from '../components/collect/RecordList.vue'
import {
  listCollections,
  listRecords,
  deleteResponse,
  batchDeleteResponses,
  downloadRecordsExport,
  downloadRecordsExcel,
  attachmentDownloadUrl,
  RECORD_STATUS_LABELS,
  type Collection,
  type CollectField,
  type RecordItem,
  type RecordStatus,
} from '../api/collect'
import { useAuthStore } from '../stores/auth'
import { useRecordReview } from '../composables/useRecordReview'
import { formatDateTime } from '../utils/datetime'

const route = useRoute()
const router = useRouter()
const authStore = useAuthStore()

const collections = ref<Collection[]>([])
const records = ref<RecordItem[]>([])
const total = ref(0)
const page = ref(1)
const pageSize = 20
const loading = ref(true)
const exporting = ref(false)
const excelExporting = ref(false)
const error = ref('')
const collectionId = ref('')
const status = ref<RecordStatus | ''>('')
const searchQuery = ref('')
const filtersExpanded = ref(false)
const statusCounts = ref<Record<RecordStatus, number>>({ pending: 0, valid: 0, invalid: 0 })
const detailVisible = ref(false)
const detail = ref<RecordItem | null>(null)
const confirmVisible = ref(false)
const removing = ref<RecordItem | null>(null)
const batchDeleteVisible = ref(false)
const batchDeleteIds = ref<number[]>([])
let searchTimer: number | undefined
let esAbort: AbortController | null = null

const {
  selected,
  batchBusy,
  error: reviewError,
  rejectVisible,
  rejectIds,
  rejectNote,
  rejectError,
  setStatuses,
  openReject,
  confirmReject,
} = useRecordReview({ reload: loadRecords, detail })

const allTotal = computed(() => statusCounts.value.pending + statusCounts.value.valid + statusCounts.value.invalid)
const activeFilterCount = computed(() => Number(!!collectionId.value) + Number(!!status.value) + Number(!!searchQuery.value.trim()))

function currentQuery(includePage = true) {
  return {
    ...(collectionId.value ? { collection_id: collectionId.value } : {}),
    ...(status.value ? { status: status.value } : {}),
    ...(searchQuery.value.trim() ? { q: searchQuery.value.trim() } : {}),
    ...(includePage ? { page: page.value, pageSize } : {}),
  }
}

async function loadCollections() {
  const res = await listCollections()
  if (res.data?.code === 0) collections.value = res.data.data.items || []
}

async function loadRecords() {
  loading.value = true
  error.value = ''
  try {
    const res = await listRecords(currentQuery())
    if (res.data?.code === 0) {
      records.value = res.data.data.items || []
      total.value = res.data.data.total || 0
      statusCounts.value = res.data.data.status_counts || { pending: 0, valid: 0, invalid: 0 }
      const validIds = new Set(records.value.map((r) => r.id))
      selected.value = new Set([...selected.value].filter((id) => validIds.has(id)))
    } else {
      error.value = res.data?.message || '加载搜集记录失败'
    }
  } catch {
    error.value = '加载搜集记录失败，请重试'
  } finally {
    loading.value = false
  }
}

function applyFilters() {
  page.value = 1
  selected.value.clear()
  router.replace({ query: { ...(collectionId.value ? { collection_id: collectionId.value } : {}), ...(status.value ? { status: status.value } : {}) } })
  loadRecords()
}

function filterByStatus(next: RecordStatus | '') {
  status.value = status.value === next ? '' : next
  applyFilters()
}

function onSearchInput() {
  window.clearTimeout(searchTimer)
  searchTimer = window.setTimeout(() => {
    page.value = 1
    selected.value.clear()
    loadRecords()
  }, 300)
}

function refresh() {
  loadRecords()
}

function onValid(id: number) {
  setStatuses([id], 'valid')
}

function onReject(id: number) {
  openReject([id])
}

function onBatchValid(ids: number[]) {
  setStatuses(ids, 'valid')
}

function onBatchReject(ids: number[]) {
  openReject(ids)
}

function onBatchDelete(ids: number[]) {
  batchDeleteIds.value = [...ids]
  batchDeleteVisible.value = true
}

function onPageChange(next: number) {
  page.value = next
  loadRecords()
}

async function exportRecords(format: 'csv' | 'json') {
  if (exporting.value) return
  exporting.value = true
  error.value = ''
  try {
    await downloadRecordsExport(currentQuery(false), format)
  } catch {
    error.value = '导出失败，请重试'
  } finally {
    exporting.value = false
  }
}

async function exportExcel() {
  if (excelExporting.value) return
  excelExporting.value = true
  error.value = ''
  try {
    await downloadRecordsExcel(currentQuery(false))
  } catch {
    error.value = 'Excel 导出失败，请重试'
  } finally {
    excelExporting.value = false
  }
}

function printRecords() {
  const params = new URLSearchParams()
  if (collectionId.value) params.set('collection_id', collectionId.value)
  if (status.value) params.set('status', status.value)
  if (searchQuery.value.trim()) params.set('q', searchQuery.value.trim())
  const base = import.meta.env.BASE_URL || '/'
  const url = new URL(`${base}print/records`, window.location.origin)
  url.search = params.toString()
  window.open(url.toString(), '_blank', 'noopener')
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

function formatTime(s: string | null) {
  return formatDateTime(s)
}

function formatSize(size: number) {
  if (size < 1024 * 1024) return `${(size / 1024).toFixed(1)} KB`
  return `${(size / 1024 / 1024).toFixed(1)} MB`
}

function showDetail(r: RecordItem) {
  detail.value = r
  detailVisible.value = true
}

function removeResponse(r: RecordItem) {
  removing.value = r
  confirmVisible.value = true
}

async function confirmRemoveResponse() {
  if (!removing.value) return
  const res = await deleteResponse(removing.value.id)
  confirmVisible.value = false
  if (res.data?.code === 0) await loadRecords()
  else error.value = res.data?.message || '删除失败'
}

async function confirmBatchDelete() {
  if (!batchDeleteIds.value.length) return
  const res = await batchDeleteResponses(batchDeleteIds.value)
  batchDeleteVisible.value = false
  if (res.data?.code === 0) {
    selected.value = new Set()
    batchDeleteIds.value = []
    await loadRecords()
  } else {
    error.value = res.data?.message || '批量删除失败'
  }
}

function connectRealtime() {
  if (!authStore.token) return
  esAbort = new AbortController()
  fetch('/api/realtime', {
    headers: { Authorization: `Bearer ${authStore.token}` },
    signal: esAbort.signal,
  }).then(async (res) => {
    if (!res.ok || !res.body) return
    const reader = res.body.getReader()
    const decoder = new TextDecoder()
    let buf = ''
    for (;;) {
      const { done, value } = await reader.read()
      if (done) break
      buf += decoder.decode(value, { stream: true })
      let idx: number
      while ((idx = buf.indexOf('\n\n')) >= 0) {
        const frame = buf.slice(0, idx)
        buf = buf.slice(idx + 2)
        const dataLine = frame.split('\n').find((l) => l.startsWith('data: '))
        if (!dataLine) continue
        try {
          const event = JSON.parse(dataLine.slice(6))
          if (event.type === 'collect' && (!collectionId.value || Number(event.data?.collection_id) === Number(collectionId.value))) loadRecords()
        } catch { /* 忽略无法解析的帧 */ }
      }
    }
  }).catch(() => {})
}

watch(() => route.query.collection_id, (value) => {
  const next = String(value || '')
  if (next !== collectionId.value) {
    collectionId.value = next
    page.value = 1
    selected.value.clear()
    loadRecords()
  }
})

watch(() => route.query.status, (value) => {
  const next = String(value || '') as RecordStatus | ''
  if (next !== status.value) {
    status.value = next
    page.value = 1
    selected.value.clear()
    loadRecords()
  }
})

onMounted(async () => {
  collectionId.value = String(route.query.collection_id || '')
  status.value = String(route.query.status || '') as RecordStatus | ''
  await loadCollections()
  await loadRecords()
  connectRealtime()
})

onBeforeUnmount(() => {
  window.clearTimeout(searchTimer)
  esAbort?.abort()
  esAbort = null
})
</script>
