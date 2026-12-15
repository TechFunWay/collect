<template>
  <div class="page-container animate-fade-in">
    <PageHeader :title="coll?.title || '汇总'" :description="coll?.description || ''">
      <template #actions>
        <!-- 只有标记了扫码维度字段的表单才显示维度入口，避免普通表单看到无用按钮 -->
        <button v-if="hasDimension" class="btn-secondary" @click="router.push(`/admin/collect/${collId}/units`)">维度组合</button>
        <button class="btn-secondary" @click="router.push(`/admin/collect/edit/${collId}`)">编辑</button>
        <button class="btn-secondary" @click="toggleStatus">{{ coll?.status === 'open' ? '关闭搜集' : '重新开放' }}</button>
        <button class="btn-brand" @click="shareVisible = true">分享</button>
      </template>
    </PageHeader>

    <div v-if="loading" class="text-sm text-muted-foreground py-16 text-center">加载中…</div>

    <template v-else-if="coll">
      <!-- 统计卡片（手机端一行四列小卡，标签短；数值/徽标自适应收紧） -->
      <div class="grid grid-cols-4 lg:grid-cols-4 gap-2 lg:gap-3">
        <div class="surface rounded-2xl p-2.5 lg:p-4 min-w-0">
          <p class="text-xs text-muted-foreground whitespace-nowrap">已填</p>
          <p class="text-base lg:text-2xl font-display font-extrabold text-brand-600 dark:text-brand-400 mt-0.5 lg:mt-1">{{ coll.response_count }}</p>
        </div>
        <div class="surface rounded-2xl p-2.5 lg:p-4 min-w-0">
          <p class="text-xs text-muted-foreground whitespace-nowrap">状态</p>
          <p class="mt-2 lg:mt-2.5"><span class="badge" :class="statusClass">{{ statusLabel }}</span></p>
        </div>
        <div class="surface rounded-2xl p-2.5 lg:p-4 min-w-0">
          <p class="text-xs text-muted-foreground whitespace-nowrap">最近提交</p>
          <p class="text-sm font-semibold text-foreground mt-2 truncate" :title="lastSubmitted">{{ lastSubmitted || '—' }}</p>
        </div>
        <div class="surface rounded-2xl p-2.5 lg:p-4 min-w-0">
          <p class="text-xs text-muted-foreground whitespace-nowrap">重复控制</p>
          <p class="text-sm font-semibold text-foreground mt-2 truncate" :title="dedupLabel">{{ dedupLabel }}</p>
        </div>
      </div>

      <!-- 操作栏 -->
      <div class="flex flex-wrap items-center gap-2 mt-3 sm:mt-5">
        <select v-model="statusFilter" class="input-field !w-auto" @change="page = 1; selected.clear(); loadResponses()">
          <option value="">全部状态</option>
          <option v-for="(label, value) in RECORD_STATUS_LABELS" :key="value" :value="value">{{ label }}</option>
        </select>
        <a class="btn-secondary !py-2 text-sm" :href="zipUrl(coll.id)">附件打包</a>
        <button class="btn-secondary !py-2 text-sm" @click="openStats">统计</button>
        <button class="btn-secondary !py-2 text-sm" @click="rosterVisible = true">催交核对</button>
        <span class="flex-1"></span>
        <span class="text-xs text-muted-foreground inline-flex items-center gap-1">
          <span class="w-1.5 h-1.5 rounded-full" :class="live ? 'bg-emerald-500 animate-pulse' : 'bg-muted-foreground/40'"></span>
          {{ live ? '实时刷新已开启' : '实时连接未建立' }}
        </span>
      </div>

      <!-- 搜索：按姓名 / 手机号 / 任意填写内容定位提交 -->
      <div class="relative mt-4">
        <svg class="absolute left-3.5 top-1/2 -translate-y-1/2 w-4 h-4 text-muted-foreground pointer-events-none" fill="none" stroke="currentColor" viewBox="0 0 24 24"><path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M21 21l-6-6m2-5a7 7 0 11-14 0 7 7 0 0114 0z"/></svg>
        <input
          v-model="searchQuery"
          type="search"
          class="input-field w-full !pl-10"
          placeholder="搜索提交内容（姓名、手机号…）"
          @input="onSearchInput"
        />
        <button
          v-if="searchQuery"
          class="absolute right-2 top-1/2 -translate-y-1/2 icon-button"
          aria-label="清空搜索"
          @click="searchQuery = ''; onSearchInput()"
        >
          <svg class="w-4 h-4" fill="none" stroke="currentColor" viewBox="0 0 24 24"><path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M6 18L18 6M6 6l12 12"/></svg>
        </button>
      </div>

      <!-- 导出与打印按当前筛选条件出数据，与「搜集记录」页保持同一套按钮 -->
      <div class="mt-3 pt-3 border-t border-border flex flex-wrap items-center gap-1.5">
        <span class="text-xs text-muted-foreground mr-1">按当前筛选条件：</span>
        <button class="btn-secondary !min-h-8 !px-2.5 text-xs" :disabled="exporting" @click="exportRecords('csv')">导出 CSV</button>
        <button class="btn-secondary !min-h-8 !px-2.5 text-xs" :disabled="exporting" @click="exportRecords('json')">导出 JSON</button>
        <button class="btn-secondary !min-h-8 !px-2.5 text-xs" :disabled="excelExporting" @click="exportExcel">导出 Excel</button>
        <button class="btn-secondary !min-h-8 !px-2.5 text-xs" @click="printRecords">打印</button>
      </div>

      <!-- 统计面板 -->
      <div v-if="statsVisible && stats" class="surface rounded-2xl mt-4 p-5 space-y-6">
        <div class="grid grid-cols-3 gap-3">
          <div class="rounded-xl bg-muted px-3 py-2.5">
            <p class="text-xs text-muted-foreground">已填份数</p>
            <p class="text-lg font-bold text-foreground">{{ stats.total }}</p>
          </div>
          <div class="rounded-xl bg-muted px-3 py-2.5">
            <p class="text-xs text-muted-foreground">今日新增</p>
            <p class="text-lg font-bold text-brand-600 dark:text-brand-400">{{ stats.today }}</p>
          </div>
          <div class="rounded-xl bg-muted px-3 py-2.5">
            <p class="text-xs text-muted-foreground">附件</p>
            <p class="text-lg font-bold text-foreground">{{ stats.attachments.files }} 个 <span class="text-xs font-normal text-muted-foreground">/ {{ formatSize(stats.attachments.size) }}</span></p>
          </div>
        </div>

        <div>
          <p class="text-sm font-semibold text-foreground mb-3">近 14 天提交趋势</p>
          <div class="overflow-x-auto pb-1">
            <div class="flex items-end gap-1.5 h-28 min-w-105" style="width: max-content; padding-right: 4px;">
              <div v-for="d in stats.daily" :key="d.date" class="flex flex-col items-center justify-end h-full" :style="{ width: '28px' }">
                <span class="text-[10px] text-muted-foreground leading-none mb-1">{{ d.count || '' }}</span>
                <div
                  class="w-5 rounded-t-md bg-brand-gradient transition-all"
                  :style="{ height: barHeight(d.count) + 'px', minHeight: d.count ? '4px' : '2px', opacity: d.count ? 1 : 0.25 }"
                ></div>
                <span class="text-[10px] text-muted-foreground mt-1">{{ d.date.slice(8) }}</span>
              </div>
            </div>
          </div>
        </div>

        <div v-if="stats.choices.length" class="space-y-5">
          <div v-for="ch in stats.choices" :key="ch.key">
            <p class="text-sm font-semibold text-foreground mb-2">
              {{ ch.label }}
              <span class="text-xs font-normal text-muted-foreground ml-1">未填 {{ ch.empty }} 份</span>
            </p>
            <div class="space-y-1.5">
              <div v-for="c in ch.counts" :key="c.option" class="flex items-center gap-2 text-sm">
                <span class="w-28 shrink-0 truncate text-muted-foreground" :title="c.option">{{ c.option }}</span>
                <div class="flex-1 h-5 rounded-lg bg-muted overflow-hidden">
                  <div class="h-full rounded-lg bg-brand-gradient" :style="{ width: choicePercent(ch, c.count) + '%' }"></div>
                </div>
                <span class="w-10 shrink-0 text-right text-muted-foreground">{{ c.count }}</span>
              </div>
            </div>
          </div>
        </div>
        <p v-else class="text-xs text-muted-foreground">表单里没有单选/多选字段，暂无分布统计</p>
      </div>

      <div v-if="reviewError" class="mb-4 rounded-xl bg-red-50 dark:bg-red-500/10 border border-red-200 dark:border-red-500/30 text-red-700 dark:text-red-300 text-sm px-4 py-3">
        {{ reviewError }}
      </div>

      <RecordList
        :records="responses"
        :loading="listLoading"
        :sort-field="sortField"
        :sort-order="sortOrder"
        @sort="onHeaderSort"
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
    </template>

    <!-- 分享弹窗 -->
    <Modal v-model="shareVisible" title="分享填写链接">
      <div class="space-y-4">
        <div class="flex gap-2">
          <input class="input-field flex-1" readonly :value="shareLink" />
          <button class="btn-brand shrink-0" @click="copy(shareLink)">{{ copiedHint === '已复制' ? '已复制' : '复制' }}</button>
        </div>
        <div class="flex justify-center">
          <img v-if="shareVisible" :src="qrcodeUrl(shareLink)" alt="填写二维码" class="w-52 h-52 rounded-xl border border-border" />
        </div>
        <p v-if="copiedHint && copiedHint !== '已复制'" class="text-xs text-red-500">{{ copiedHint }}</p>
        <p class="text-xs text-muted-foreground text-center">队员手机扫码或打开链接即可填写，无需注册登录</p>
        <div v-if="coll?.allow_edit" class="rounded-xl bg-muted p-3 text-xs text-muted-foreground">
          已开启「允许修改」：填写者提交后凭修改码可修改自己的提交；你也可以用链接 + 修改码代为修改。
        </div>
        <div class="flex items-center justify-between pt-2 border-t border-border">
          <span class="text-sm text-muted-foreground">链接泄露？重置后旧链接立即失效</span>
          <button class="text-sm text-red-500 hover:underline" @click="reset">重置链接</button>
        </div>
      </div>
    </Modal>

    <!-- 催交核对弹窗 -->
    <Modal v-model="rosterVisible" title="催交核对">
      <div class="space-y-4">
        <div v-if="!rosterResult">
          <p class="text-sm text-muted-foreground">把应交名单粘贴进来（每行一个，姓名 / 手机号 / 编号均可），与已提交记录自动比对，找出还没交的人。</p>
          <textarea v-model="rosterInput" class="input-field w-full min-h-40 mt-3" placeholder="张三&#10;13800138000&#10;李四"></textarea>
          <p v-if="rosterError" class="text-sm text-red-500 mt-2">{{ rosterError }}</p>
          <button class="btn-brand w-full mt-3" :disabled="rosterRunning" @click="runRoster">
            {{ rosterRunning ? '核对中…' : '开始核对' }}
          </button>
        </div>
        <div v-else>
          <div class="grid grid-cols-2 gap-3">
            <div class="rounded-xl bg-emerald-50 dark:bg-emerald-500/10 px-3 py-2.5">
              <p class="text-xs text-emerald-700 dark:text-emerald-400">已交</p>
              <p class="text-xl font-bold text-emerald-600 dark:text-emerald-400">{{ rosterResult.submitted }}</p>
            </div>
            <div class="rounded-xl bg-red-50 dark:bg-red-500/10 px-3 py-2.5">
              <p class="text-xs text-red-600 dark:text-red-400">未交</p>
              <p class="text-xl font-bold text-red-500">{{ rosterResult.missing.length }}</p>
            </div>
          </div>
          <div v-if="rosterResult.missing.length" class="mt-4">
            <p class="text-xs text-muted-foreground mb-2">未交名单（点击一键复制）</p>
            <button
              class="w-full text-left rounded-xl border-2 border-dashed border-border p-3 hover:border-red-300 transition-colors"
              @click="copyMissing"
            >
              <div class="flex flex-wrap gap-1.5">
                <span v-for="m in rosterResult.missing" :key="m" class="px-2 py-0.5 rounded-lg bg-red-50 dark:bg-red-500/10 text-red-600 dark:text-red-400 text-sm">{{ m }}</span>
              </div>
            </button>
          </div>
          <p v-else class="text-sm text-emerald-600 dark:text-emerald-400 mt-4 text-center font-medium">全部到齐，无需催交 🎉</p>
          <button class="btn-secondary w-full mt-4" @click="rosterResult = null">重新核对</button>
        </div>
      </div>
    </Modal>

    <!-- 详情弹窗 -->
    <Modal v-model="detailVisible" title="搜集记录详情">
      <div v-if="detail" class="space-y-4">
        <div class="flex items-start justify-between gap-3">
          <div class="min-w-0">
            <p class="text-xs text-muted-foreground">搜集名称</p>
            <p class="font-semibold text-foreground break-all">{{ detail.collection_title || coll?.title }}</p>
          </div>
          <span class="badge shrink-0" :class="recordStatusClass(detail.status)">{{ recordStatusLabel(detail.status) }}</span>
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
        <div v-for="f in detail.fields.length ? detail.fields : (coll?.fields || [])" :key="f.key" class="text-sm">
          <p class="text-muted-foreground text-xs mb-1">{{ f.label }}</p>
          <p class="text-foreground whitespace-pre-wrap break-all">
            {{ detailValue(detail, f) || '—' }}
          </p>
        </div>
        <div v-if="detail.attachments.length" class="pt-3 border-t border-border">
          <p class="text-muted-foreground text-xs mb-2">附件（点击下载）</p>
          <div class="space-y-1.5">
            <a
              v-for="a in detail.attachments"
              :key="a.id"
              :href="attachmentDownloadUrl(a.id)"
              class="flex items-center justify-between rounded-xl bg-muted px-3 py-2 text-sm hover:bg-border/60 transition-colors"
            >
              <span class="truncate text-foreground">{{ a.name }}</span>
              <span class="shrink-0 text-xs text-muted-foreground ml-2">{{ (a.size / 1024).toFixed(1) }} KB</span>
            </a>
          </div>
        </div>
        <div class="pt-3 border-t border-border text-xs text-muted-foreground space-y-1">
          <p>修改码：<span class="font-mono font-bold text-foreground">{{ detail.edit_code }}</span></p>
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

    <ConfirmDialog
      v-model="confirmVisible"
      title="删除搜集记录"
      :message="`确定删除这条提交吗？删除后可在回收站恢复。`"
      @confirm="confirmRemoveResponse"
    />
    <ConfirmDialog
      v-model="batchDeleteVisible"
      title="批量删除搜集记录"
      :message="`确定删除选中的 ${batchDeleteIds.length} 条提交吗？删除后可在回收站恢复。`"
      @confirm="confirmBatchDelete"
    />
  </div>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import PageHeader from '../components/PageHeader.vue'
import Modal from '../components/Modal.vue'
import ConfirmDialog from '../components/ConfirmDialog.vue'
import RecordList from '../components/collect/RecordList.vue'
import {
  getCollection,
  listResponses,
  deleteResponse,
  batchDeleteResponses,
  updateCollection,
  resetToken,
  downloadRecordsExport,
  downloadRecordsExcel,
  type RecordSortField,
  type RecordSortOrder,
  zipUrl,
  qrcodeUrl,
  attachmentDownloadUrl,
  rosterCheck,
  getStats,
  DEDUP_STRATEGY_LABELS,
  RECORD_STATUS_LABELS,
  type RecordStatus,
  type Collection,
  type CollectField,
  type RecordItem,
  type RosterResult,
  type CollectStats,
  type StatsChoice,
} from '../api/collect'
import { useAuthStore } from '../stores/auth'
import { useRecordReview } from '../composables/useRecordReview'
import { formatDateTime } from '../utils/datetime'
import { useRealtime } from '../utils/realtime'
import { copyText } from '../utils/clipboard'

const route = useRoute()
const router = useRouter()
const authStore = useAuthStore()
const collId = computed(() => String(route.params.id))

const coll = ref<Collection | null>(null)
const responses = ref<RecordItem[]>([])
const total = ref(0)
const page = ref(1)
const pageSize = 20
// 排序：列表、导出、打印共用这一份，保证三处顺序一致
const sortField = ref<RecordSortField>('submitted')
const sortOrder = ref<RecordSortOrder>('desc')

/** 排序变化时回到第一页并重新加载 */
// 表头点击排序
function onHeaderSort(field: RecordSortField, order: RecordSortOrder) {
  sortField.value = field
  sortOrder.value = order
  page.value = 1
  selected.value.clear()
  loadResponses()
}
const loading = ref(true)
const listLoading = ref(false)
const searchQuery = ref('')
const statusFilter = ref<RecordStatus | ''>('')
let searchTimer: number | undefined

const shareVisible = ref(false)
const detailVisible = ref(false)
const detail = ref<RecordItem | null>(null)
const confirmVisible = ref(false)
const removing = ref<RecordItem | null>(null)
const batchDeleteVisible = ref(false)
const batchDeleteIds = ref<number[]>([])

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
} = useRecordReview({ reload: loadResponses, detail })

// 催交核对
const rosterVisible = ref(false)
const rosterInput = ref('')
const rosterRunning = ref(false)
const rosterError = ref('')
const rosterResult = ref<RosterResult | null>(null)

// 统计面板
const statsVisible = ref(false)
const stats = ref<CollectStats | null>(null)

const isExpired = computed(() => coll.value?.deadline ? new Date(coll.value.deadline).getTime() < Date.now() : false)
const statusLabel = computed(() => {
  if (coll.value?.status === 'closed') return '已关闭'
  if (isExpired.value) return '已截止'
  return '收集中'
})
const statusClass = computed(() => {
  if (coll.value?.status === 'closed') return 'bg-muted text-muted-foreground'
  if (isExpired.value) return 'bg-red-50 dark:bg-red-500/10 text-red-600 dark:text-red-400'
  return 'bg-brand-50 dark:bg-brand-500/15 text-brand-700 dark:text-brand-300'
})
const lastSubmitted = computed(() => responses.value[0] ? formatTime(responses.value[0].submitted_at) : '')
const dedupLabel = computed(() => {
  if (!coll.value?.dedup_field) return '不限'
  const f = (coll.value.fields || []).find((x) => x.key === coll.value?.dedup_field)
  const strategy = DEDUP_STRATEGY_LABELS[coll.value.dedup_strategy] || coll.value.dedup_strategy
  return f ? `${strategy}（按${f.label}）` : strategy
})

// 分享链接基址：优先用服务端算的 share_base（网关域上已是应用直连地址，
// 队员没有 NAS 账号也打得开）；拿不到才退回当前页面地址。
const shareLink = computed(() => {
  const base = coll.value?.share_base
    || `${window.location.origin}${import.meta.env.BASE_URL || '/'}`
  return `${base.replace(/\/+$/, '')}/f/${coll.value?.token || ''}`
})

// ---- 数据加载 ----

async function loadColl() {
  const res = await getCollection(collId.value)
  if (res.data?.code === 0) {
    const data: Collection = res.data.data
    coll.value = data
  }
}

async function loadResponses() {
  listLoading.value = true
  try {
    const res = await listResponses(
      collId.value,
      page.value,
      pageSize,
      searchQuery.value,
      statusFilter.value,
      sortField.value,
      sortOrder.value,
    )
    if (res.data?.code === 0) {
      const items: RecordItem[] = res.data.data.items || []
      responses.value = items.map((item) => ({
        ...item,
        collection_id: item.collection_id || coll.value?.id || Number(collId.value),
        collection_title: item.collection_title || coll.value?.title || '',
        fields: item.fields || coll.value?.fields || [],
        review_note: item.review_note || '',
      }))
      total.value = res.data.data.total || 0
      const validIds = new Set(responses.value.map((item) => item.id))
      selected.value = new Set([...selected.value].filter((id) => validIds.has(id)))
      // 「已填」统计卡始终展示真实总份数；搜索过滤时不能拿过滤后的数覆盖。
      if (coll.value && !searchQuery.value.trim() && !statusFilter.value) coll.value.response_count = total.value
    }
  } finally {
    listLoading.value = false
  }
}

// 搜索防抖：停顿 300ms 后回到第一页重新拉取。
function onSearchInput() {
  window.clearTimeout(searchTimer)
  searchTimer = window.setTimeout(() => {
    page.value = 1
    selected.value.clear()
    loadResponses()
  }, 300)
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
  loadResponses()
}

async function toggleStatus() {
  if (!coll.value) return
  const status = coll.value.status === 'open' ? 'closed' : 'open'
  const res = await updateCollection(coll.value.id, { status })
  if (res.data?.code === 0) coll.value.status = status
}

async function reset() {
  if (!coll.value) return
  const res = await resetToken(coll.value.id)
  if (res.data?.code === 0) {
    coll.value.token = res.data.data.token
  }
}

async function removeResponse(r: RecordItem) {
  removing.value = r
  confirmVisible.value = true
}

// ---- 催交核对 ----

async function runRoster() {
  rosterError.value = ''
  const items = rosterInput.value
    .split(/[\n\r]+|、|，|,|;|；/)
    .map((s) => s.trim())
    .filter(Boolean)
  if (items.length === 0) {
    rosterError.value = '请先粘贴名单（每行一个）'
    return
  }
  rosterRunning.value = true
  try {
    const res = await rosterCheck(collId.value, items)
    if (res.data?.code === 0) {
      rosterResult.value = res.data.data
    } else {
      rosterError.value = res.data?.message || '核对失败，请重试'
    }
  } catch {
    rosterError.value = '核对失败，请重试'
  } finally {
    rosterRunning.value = false
  }
}

async function copyMissing() {
  if (!rosterResult.value) return
  await copyText(rosterResult.value.missing.join('\n'))
}

// ---- 统计面板 ----

async function openStats() {
  statsVisible.value = !statsVisible.value
  if (statsVisible.value) await loadStats()
}

async function loadStats() {
  const res = await getStats(collId.value)
  if (res.data?.code === 0) stats.value = res.data.data
}

const maxDaily = computed(() => Math.max(1, ...(stats.value?.daily || []).map((d) => d.count)))
function barHeight(count: number) {
  return Math.round((count / maxDaily.value) * 72)
}
function choicePercent(ch: StatsChoice, count: number) {
  const max = Math.max(1, ...ch.counts.map((x) => x.count))
  return Math.round((count / max) * 100)
}
function formatSize(size: number) {
  if (size < 1024 * 1024) return `${(size / 1024).toFixed(1)} KB`
  return `${(size / 1024 / 1024).toFixed(1)} MB`
}

async function confirmRemoveResponse() {
  if (!removing.value) return
  await deleteResponse(removing.value.id)
  confirmVisible.value = false
  await Promise.all([loadResponses(), loadColl()])
}

async function confirmBatchDelete() {
  if (!batchDeleteIds.value.length) return
  await batchDeleteResponses(batchDeleteIds.value)
  batchDeleteVisible.value = false
  batchDeleteIds.value = []
  selected.value = new Set()
  await Promise.all([loadResponses(), loadColl()])
}

// ---- 展示辅助 ----

function cellText(r: RecordItem, f: CollectField): string {
  const v = r.values?.[f.key]
  if (v === undefined || v === null) return ''
  if (Array.isArray(v)) {
    if (f.type === 'file') {
      return v.map((x) => (x as { name?: string }).name || '').filter(Boolean).join('；')
    }
    return v.map((x) => String(x)).join('、')
  }
  return String(v)
}

function detailValue(r: RecordItem, f: CollectField): string {
  return cellText(r, f)
}

function recordStatusLabel(status: RecordStatus) {
  return RECORD_STATUS_LABELS[status] || status
}

function recordStatusClass(status: RecordStatus) {
  if (status === 'valid') return 'bg-emerald-50 dark:bg-emerald-500/10 text-emerald-700 dark:text-emerald-400'
  if (status === 'invalid') return 'bg-red-50 dark:bg-red-500/10 text-red-600 dark:text-red-400'
  return 'bg-amber-50 dark:bg-amber-500/10 text-amber-700 dark:text-amber-400'
}

function formatTime(s: string | null) {
  return formatDateTime(s)
}

function showDetail(r: RecordItem) {
  detail.value = r
  detailVisible.value = true
}

// ---- 导出与打印（与「搜集记录」页同一套实现，按当前筛选条件出数据）----
const exporting = ref(false)
const excelExporting = ref(false)

/** 当前筛选条件转成接口参数，两个导出与打印共用。 */
function currentExportQuery() {
  return {
    collection_id: Number(collId.value),
    status: statusFilter.value || undefined,
    q: searchQuery.value.trim() || undefined,
    // 导出按当前排序，与列表看到的顺序一致
    sort: sortField.value,
    order: sortOrder.value,
  }
}

async function exportRecords(format: 'csv' | 'json') {
  if (exporting.value) return
  exporting.value = true
  try {
    await downloadRecordsExport(currentExportQuery(), format)
  } catch {
    // 失败静默：导出接口失败时浏览器不会有文件，用户重试即可
  } finally {
    exporting.value = false
  }
}

async function exportExcel() {
  if (excelExporting.value) return
  excelExporting.value = true
  try {
    await downloadRecordsExcel(currentExportQuery())
  } catch {
    // 同上
  } finally {
    excelExporting.value = false
  }
}

// 打印走独立的打印页，带当前筛选条件过去
function printRecords() {
  const params = new URLSearchParams()
  params.set('collection_id', String(collId.value))
  if (statusFilter.value) params.set('status', statusFilter.value)
  if (searchQuery.value.trim()) params.set('q', searchQuery.value.trim())
  // 打印同样按当前排序
  params.set('sort', sortField.value)
  params.set('order', sortOrder.value)
  const base = import.meta.env.BASE_URL || '/'
  const url = new URL(`${base}print/records`, window.location.origin)
  url.search = params.toString()
  window.open(url.toString(), '_blank', 'noopener')
}

// 是否标记了扫码维度字段：决定要不要显示「维度组合」入口。
const hasDimension = computed(() => (coll.value?.fields || []).some((f) => f.dimension))

// 复制分享链接：非 HTTPS 环境下 navigator.clipboard 不可用，走 copyText 的降级路径。
// 复制成功/失败都给按钮文案反馈，失败要提示手动复制，不能假装成功。
const copiedHint = ref('')
let copiedTimer: number | undefined

async function copy(text: string) {
  const ok = await copyText(text)
  copiedHint.value = ok ? '已复制' : '复制失败，请手动选择链接复制'
  window.clearTimeout(copiedTimer)
  copiedTimer = window.setTimeout(() => (copiedHint.value = ''), ok ? 1800 : 4000)
}

// ---- 实时刷新（SSE）----
// 原生 EventSource 不能带 Authorization，框架中间件也不认 ?token=；
// 改用 fetch + ReadableStream 手动解析 SSE 帧，行为与 EventSource 一致。

const realtime = useRealtime((event) => {
  if (event.type === 'collect' && event.data?.collection_id === Number(collId.value)) {
    loadResponses()
    loadColl()
    if (statsVisible.value) loadStats()
  }
}, () => authStore.token)
const live = realtime.live

onBeforeUnmount(() => {
  window.clearTimeout(searchTimer)
})

onMounted(async () => {
  loading.value = true
  try {
    await loadColl()
    await loadResponses()
  } finally {
    loading.value = false
  }
  realtime.start()
})
</script>
