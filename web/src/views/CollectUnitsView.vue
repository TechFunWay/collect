<template>
  <div>
    <PageHeader title="维度组合" :subtitle="`一个表单承载成百上千个「${dimLabel}」组合，每个组合一张短码二维码`">
      <template #actions>
        <button class="btn-ghost" @click="goBack">返回表单</button>
      </template>
    </PageHeader>

    <!-- 未标记维度字段时的引导 -->
    <div v-if="!loading && dims.length === 0" class="surface rounded-2xl p-8 text-center">
      <p class="text-sm text-muted-foreground mb-3">这个表单还没有标记「扫码维度」字段。</p>
      <p class="text-xs text-muted-foreground mb-4">
        去表单设置里，把会变动的字段（比如产品名称、车间）勾上「扫码维度」，
        就能在这里批量生成组合与二维码。
      </p>
      <button class="btn-brand" @click="goEdit">去表单设置</button>
    </div>

    <template v-else-if="!loading">
      <!-- 概览 + 操作条 -->
      <div class="grid grid-cols-2 sm:grid-cols-4 gap-3 mb-4">
        <div class="surface rounded-xl p-3">
          <p class="text-xs text-muted-foreground">组合总数</p>
          <p class="text-xl font-bold text-foreground">{{ total }}</p>
        </div>
        <div class="surface rounded-xl p-3">
          <p class="text-xs text-muted-foreground">启用中</p>
          <p class="text-xl font-bold text-verify">{{ activeCount }}</p>
        </div>
        <div class="surface rounded-xl p-3">
          <p class="text-xs text-muted-foreground">已停用</p>
          <p class="text-xl font-bold text-muted-foreground">{{ total - activeCount }}</p>
        </div>
        <div class="surface rounded-xl p-3">
          <p class="text-xs text-muted-foreground">今日已交</p>
          <p class="text-xl font-bold text-brand-600 dark:text-brand-400">{{ submittedCount }}</p>
        </div>
      </div>

      <div class="surface rounded-2xl p-4 mb-4">
        <div class="flex flex-wrap items-center gap-2">
          <input v-model="keyword" class="input-field w-48 !py-1.5" placeholder="搜索组合名或短码" @keyup.enter="reload(1)" />
          <select v-model="statusFilter" class="input-field !w-28 !py-1.5" @change="reload(1)">
            <option value="">全部状态</option>
            <option value="active">启用中</option>
            <option value="disabled">已停用</option>
          </select>
          <button class="btn-ghost !py-1.5" @click="reload(1)">刷新</button>
          <div class="flex-1"></div>
          <button v-if="canGenerate" class="btn-ghost !py-1.5" @click="openGenerate">从数据集生成</button>
          <button class="btn-ghost !py-1.5" @click="openImport">批量导入</button>
          <button class="btn-ghost !py-1.5" @click="openCreate">新增一个</button>
          <button class="btn-brand !py-1.5" @click="printLabels">打印二维码</button>
        </div>
      </div>

      <!-- 列表 -->
      <div class="surface rounded-2xl overflow-hidden">
        <div v-if="items.length === 0" class="p-10 text-center text-sm text-muted-foreground">
          {{ keyword || statusFilter ? '没有匹配的组合' : '还没有维度组合，点「批量导入」开始' }}
        </div>
        <table v-else class="w-full text-sm">
          <thead class="bg-muted/50 text-xs text-muted-foreground">
            <tr>
              <th class="px-3 py-2 text-left font-medium">组合</th>
              <th class="px-3 py-2 text-left font-medium w-24">短码</th>
              <th class="px-3 py-2 text-left font-medium w-20">状态</th>
              <th class="px-3 py-2 text-left font-medium w-20">已交</th>
              <th class="px-3 py-2 text-right font-medium w-40">操作</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="u in items" :key="u.id" class="border-t border-border hover:bg-muted/30">
              <td class="px-3 py-2 text-foreground">{{ u.label || '（未命名）' }}</td>
              <td class="px-3 py-2 font-mono text-xs text-muted-foreground">{{ u.code }}</td>
              <td class="px-3 py-2">
                <span
                  class="badge"
                  :class="u.status === 'active'
                    ? 'bg-emerald-50 dark:bg-emerald-500/10 text-emerald-700 dark:text-emerald-400'
                    : 'bg-muted text-muted-foreground'"
                >
                  {{ u.status === 'active' ? '启用' : '停用' }}
                </span>
              </td>
              <td class="px-3 py-2 text-muted-foreground">{{ u.submit_count || 0 }}</td>
              <td class="px-3 py-2 text-right whitespace-nowrap">
                <button class="text-brand-600 dark:text-brand-400 hover:underline text-xs" @click="showQr(u)">二维码</button>
                <button class="ml-3 text-muted-foreground hover:underline text-xs" @click="toggleStatus(u)">
                  {{ u.status === 'active' ? '停用' : '启用' }}
                </button>
                <button class="ml-3 text-red-500 hover:underline text-xs" @click="remove(u)">删除</button>
              </td>
            </tr>
          </tbody>
        </table>
      </div>

      <!-- 分页 -->
      <div v-if="total > pageSize" class="flex items-center justify-between mt-3 text-sm">
        <span class="text-muted-foreground">共 {{ total }} 个，第 {{ page }} / {{ totalPages }} 页</span>
        <div class="flex gap-2">
          <button class="btn-ghost !py-1" :disabled="page <= 1" @click="reload(page - 1)">上一页</button>
          <button class="btn-ghost !py-1" :disabled="page >= totalPages" @click="reload(page + 1)">下一页</button>
        </div>
      </div>
    </template>

    <div v-else class="text-sm text-muted-foreground py-16 text-center">加载中…</div>

    <!-- 从数据集生成：每个维度字段选一个数据集，多维度取笛卡尔积 -->
    <Modal v-model="generateVisible" title="从数据集生成维度组合">
      <div class="space-y-3">
        <p class="text-xs text-muted-foreground">
          为每个扫码维度字段选一个数据集，系统按它们的取值生成全部组合并分配短码。
          已存在的组合会自动跳过，可以反复执行。
        </p>
        <div v-for="d in dims" :key="d.key">
          <label class="block text-sm font-medium text-foreground mb-1">{{ d.label }}</label>
          <select v-model="genPicks[d.key]" class="input-field w-full cursor-pointer">
            <option :value="0">（不参与生成）</option>
            <option v-for="ds in datasets" :key="ds.id" :value="ds.id">
              {{ ds.name }}（{{ ds.item_count }} 条）
            </option>
          </select>
        </div>
        <p v-if="genPreview" class="text-sm text-brand-600 dark:text-brand-400">{{ genPreview }}</p>
        <p v-if="genResult" class="text-sm text-verify">
          新增 {{ genResult.created }} 个，跳过已存在 {{ genResult.skipped }} 个，现有共 {{ genResult.total }} 个
        </p>
        <p v-if="genError" class="text-sm text-red-500">{{ genError }}</p>
        <div class="flex justify-end gap-2 pt-1">
          <button class="btn-ghost" @click="generateVisible = false">关闭</button>
          <button class="btn-brand" :disabled="generating || !genPreview" @click="doGenerate">
            {{ generating ? '生成中…' : '开始生成' }}
          </button>
        </div>
      </div>
    </Modal>

    <!-- 批量导入弹窗 -->
    <Modal v-model="importVisible" title="批量导入维度组合">
      <div class="space-y-3">
        <p class="text-xs text-muted-foreground">
          每行一个组合，列的顺序是：{{ dims.map((d) => d.label).join(' → ') }}。
          支持从表格直接粘贴（制表符分隔），也可以用逗号或竖线分隔；
          首行表头、空行、# 开头的注释会自动跳过，已存在的组合自动忽略。
        </p>
        <textarea
          v-model="importText"
          class="input-field w-full min-h-48 font-mono text-xs"
          :placeholder="importPlaceholder"
        ></textarea>
        <p v-if="importResult" class="text-sm" :class="importResult.created ? 'text-verify' : 'text-muted-foreground'">
          新增 {{ importResult.created }} 个，跳过重复 {{ importResult.skipped }} 个，失败 {{ importResult.failed }} 个
        </p>
        <p v-if="importError" class="text-sm text-red-500">{{ importError }}</p>
        <div class="flex justify-end gap-2 pt-1">
          <button class="btn-ghost" @click="importVisible = false">关闭</button>
          <button class="btn-brand" :disabled="importing || !importText.trim()" @click="doImport">
            {{ importing ? '导入中…' : '开始导入' }}
          </button>
        </div>
      </div>
    </Modal>

    <!-- 新增单个弹窗 -->
    <Modal v-model="createVisible" title="新增维度组合">
      <div class="space-y-3">
        <div v-for="d in dims" :key="d.key">
          <label class="block text-sm font-medium text-foreground mb-1">{{ d.label }}</label>
          <!-- 选项固定的字段用下拉，避免盲输入一个不在选项里的值 -->
          <select
            v-if="d.type === 'select'"
            v-model="createValues[d.key]"
            class="input-field w-full cursor-pointer"
          >
            <option value="">请选择{{ d.label }}</option>
            <option v-for="opt in d.options || []" :key="opt" :value="opt">{{ opt }}</option>
          </select>
          <!-- 多选：下拉逐个添加。v-if 链中间不能插别的元素，否则 v-else 会绑错 -->
          <template v-else-if="d.type === 'multiselect'">
            <select
              :value="''"
              class="input-field w-full cursor-pointer"
              @change="onMultiPick(d.key, ($event.target as HTMLSelectElement).value)"
            >
              <option value="">选择后逐个添加{{ d.label }}</option>
              <option
                v-for="opt in (d.options || []).filter((o) => !pickedList(d.key).includes(o))"
                :key="opt"
                :value="opt"
              >{{ opt }}</option>
            </select>
            <div v-if="pickedList(d.key).length" class="flex flex-wrap gap-1.5 mt-1.5">
              <span
                v-for="p in pickedList(d.key)"
                :key="p"
                class="inline-flex items-center gap-1 px-2 py-0.5 rounded-md bg-brand-50 dark:bg-brand-500/15 text-xs text-brand-700 dark:text-brand-300"
              >
                {{ p }}
                <button type="button" class="text-brand-600 dark:text-brand-300 hover:text-red-500" @click="removePick(d.key, p)">×</button>
              </span>
            </div>
          </template>
          <input
            v-else
            v-model="createValues[d.key]"
            class="input-field w-full"
            :placeholder="`请输入${d.label}`"
          />
        </div>
        <p v-if="createError" class="text-sm text-red-500">{{ createError }}</p>
        <div class="flex justify-end gap-2 pt-1">
          <button class="btn-ghost" @click="createVisible = false">取消</button>
          <button class="btn-brand" :disabled="creating" @click="doCreate">{{ creating ? '保存中…' : '保存' }}</button>
        </div>
      </div>
    </Modal>

    <!-- 二维码弹窗：可切换是否带名称，并下载图片用于打印标签 -->
    <Modal v-model="qrVisible" :title="qrUnit ? qrUnit.label : '二维码'">
      <div v-if="qrUnit" class="space-y-3">
        <!-- 预览区：带名称时二维码下方显示组合名，贴标签时一眼能认出 -->
        <div ref="qrCardRef" class="bg-white rounded-xl p-4 mx-auto w-64">
          <img :src="qrImage(qrUnit.code)" :alt="qrUnit.label" class="w-full aspect-square" />
          <p v-if="qrWithLabel" class="mt-2 text-center text-sm font-bold text-gray-900 break-words leading-snug">
            {{ qrUnit.label }}
          </p>
          <p v-if="qrWithCode" class="mt-0.5 text-center text-[11px] font-mono text-gray-500">
            {{ qrUnit.code }}
          </p>
        </div>

        <!-- 选项 -->
        <div class="flex flex-wrap items-center justify-center gap-3 text-sm">
          <label class="inline-flex items-center gap-1.5 cursor-pointer text-foreground">
            <input v-model="qrWithLabel" type="checkbox" class="accent-brand-600" />
            带名称
          </label>
          <label class="inline-flex items-center gap-1.5 cursor-pointer text-foreground">
            <input v-model="qrWithCode" type="checkbox" class="accent-brand-600" />
            带短码
          </label>
        </div>

        <p class="text-xs text-muted-foreground break-all text-center">{{ scanUrl(qrUnit.code) }}</p>

        <div class="flex justify-center gap-2">
          <button class="btn-ghost" @click="copyScanUrl(qrUnit.code)">复制链接</button>
          <button class="btn-brand" :disabled="downloadingQr" @click="downloadQr">
            {{ downloadingQr ? '生成中…' : '下载图片' }}
          </button>
        </div>
      </div>
    </Modal>

    <ConfirmDialog
      v-model="confirmVisible"
      title="删除维度组合"
      :message="`确定删除「${pendingDelete?.label || ''}」吗？删除后该二维码立即失效，已提交的记录不受影响。`"
      confirm-text="删除"
      @confirm="doDelete"
    />
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import PageHeader from '../components/PageHeader.vue'
import Modal from '../components/Modal.vue'
import ConfirmDialog from '../components/ConfirmDialog.vue'
import {
  createUnit, deleteUnit, getCollection, getUnitStats, importUnits,
  listUnits, updateUnit,
  listDatasets, generateUnitsFromDatasets,
  type CollectField, type CollectUnit, type Dataset,
} from '../api/collect'
import { copyText } from '../utils/clipboard'
import { buildScanUrl, preloadServicePort } from '../utils/scan-link'

const route = useRoute()
const router = useRouter()
const collId = computed(() => String(route.params.id || ''))

const loading = ref(true)
// 直连端口：网关下拼扫码地址要用
const servicePort = ref('')
const items = ref<CollectUnit[]>([])
const total = ref(0)
const page = ref(1)
const pageSize = ref(50)
const keyword = ref('')
const statusFilter = ref('')
const dims = ref<CollectField[]>([])
const collTitle = ref('')
const submittedMap = ref<Record<number, number>>({})

const dimLabel = computed(() => dims.value.map((d) => d.label).join(' + ') || '维度')
const totalPages = computed(() => Math.max(1, Math.ceil(total.value / pageSize.value)))
const activeCount = computed(() => items.value.filter((u) => u.status === 'active').length)
const submittedCount = computed(() => Object.keys(submittedMap.value).length)

// ---- 加载 ----

async function loadCollection() {
  const res = await getCollection(collId.value)
  if (res.data?.code === 0) {
    collTitle.value = res.data.data.title
    dims.value = (res.data.data.fields || []).filter((f: CollectField) => f.dimension)
  }
}

async function reload(toPage?: number) {
  if (toPage) page.value = toPage
  const res = await listUnits(collId.value, {
    page: page.value,
    page_size: pageSize.value,
    q: keyword.value.trim(),
    status: statusFilter.value,
  })
  if (res.data?.code === 0) {
    items.value = res.data.data.items || []
    total.value = res.data.data.total || 0
  }
}

async function loadStats() {
  const res = await getUnitStats(collId.value)
  if (res.data?.code === 0) {
    const m: Record<number, number> = {}
    for (const r of res.data.data.items || []) m[r.unit_id] = r.count
    submittedMap.value = m
  }
}

onMounted(async () => {
  try {
    // 先取直连端口（拼二维码地址要用），再加载数据
    servicePort.value = await preloadServicePort()
    await loadCollection()
    if (dims.value.length > 0) {
      await Promise.all([reload(), loadStats(), loadDatasets()])
    }
  } finally {
    loading.value = false
  }
})

// ---- 导航 ----

function goBack() { router.push(`/admin/collect/${collId.value}/responses`) }
function goEdit() { router.push(`/admin/collect/edit/${collId.value}`) }

// ---- 从数据集生成 ----

const datasets = ref<Dataset[]>([])
const generateVisible = ref(false)
const generating = ref(false)
const genError = ref('')
const genResult = ref<{ created: number; skipped: number; total: number } | null>(null)
const genPicks = reactive<Record<string, number>>({})

// 至少有一个维度字段绑了数据集才显示入口
const canGenerate = computed(() => datasets.value.length > 0 && dims.value.length > 0)

// 生成前的预估：把选中的数据集体量相乘，让用户知道会生成多少
const genPreview = computed(() => {
  const picked = dims.value.filter((d) => (genPicks[d.key] || 0) > 0)
  if (picked.length === 0) return ''
  let total = 1
  const parts: string[] = []
  for (const d of picked) {
    const ds = datasets.value.find((x) => x.id === genPicks[d.key])
    if (!ds) continue
    total *= ds.item_count
    parts.push(`${d.label} ${ds.item_count} 条`)
  }
  return `将生成 ${parts.join(' × ')} = ${total} 个组合`
})

async function loadDatasets() {
  try {
    const res = await listDatasets({ page: 1, page_size: 100 })
    if (res.data?.code === 0) {
      datasets.value = res.data.data.items || []
    }
  } catch {
    // 数据集加载失败就不显示生成入口
  }
}

function openGenerate() {
  for (const k of Object.keys(genPicks)) delete genPicks[k]
  for (const d of dims.value) {
    // 维度字段若已绑数据集，默认选中它，省得再挑一次
    genPicks[d.key] = d.dataset_id || 0
  }
  genError.value = ''
  genResult.value = null
  generateVisible.value = true
}

async function doGenerate() {
  const picked = dims.value.filter((d) => (genPicks[d.key] || 0) > 0)
  if (picked.length === 0) return
  generating.value = true
  genError.value = ''
  genResult.value = null
  try {
    const res = await generateUnitsFromDatasets(
      collId.value,
      picked.map((d) => d.key),
      picked.map((d) => genPicks[d.key]),
    )
    if (res.data?.code === 0) {
      genResult.value = res.data.data
      await Promise.all([reload(1), loadStats()])
    } else {
      genError.value = res.data?.message || '生成失败'
    }
  } catch (e: unknown) {
    genError.value =
      (e as { response?: { data?: { message?: string } } })?.response?.data?.message || '生成失败，请重试'
  } finally {
    generating.value = false
  }
}

// ---- 导入 ----

const importVisible = ref(false)
const importText = ref('')
const importing = ref(false)
const importResult = ref<{ created: number; skipped: number; failed: number } | null>(null)
const importError = ref('')

const importPlaceholder = computed(() => {
  const sample = dims.value.map((d, i) => `${d.label}${i + 1}`).join('\t')
  return `${dims.value.map((d) => d.label).join('\t')}\n${sample}`
})

function openImport() {
  importText.value = ''
  importResult.value = null
  importError.value = ''
  importVisible.value = true
}

async function doImport() {
  importing.value = true
  importError.value = ''
  try {
    const res = await importUnits(collId.value, importText.value)
    if (res.data?.code === 0) {
      importResult.value = res.data.data
      await Promise.all([reload(1), loadStats()])
    } else {
      importError.value = res.data?.message || '导入失败'
    }
  } catch {
    importError.value = '导入失败，请重试'
  } finally {
    importing.value = false
  }
}

// ---- 新增 ----

const createVisible = ref(false)
const createValues = reactive<Record<string, string>>({})
const creating = ref(false)
const createError = ref('')

function openCreate() {
  for (const k of Object.keys(createValues)) delete createValues[k]
  for (const d of dims.value) createValues[d.key] = ''
  for (const k of Object.keys(multiPicks)) delete multiPicks[k]
  createError.value = ''
  createVisible.value = true
}

// 多选维度字段：用下拉逐个添加，避免让用户手打逗号串
const multiPicks = reactive<Record<string, string[]>>({})

function pickedList(key: string): string[] {
  return multiPicks[key] || []
}

function onMultiPick(key: string, val: string) {
  if (!val) return
  const list = multiPicks[key] || (multiPicks[key] = [])
  if (!list.includes(val)) list.push(val)
  createValues[key] = list.join(',')
}

function removePick(key: string, val: string) {
  const list = multiPicks[key] || []
  const i = list.indexOf(val)
  if (i >= 0) list.splice(i, 1)
  createValues[key] = list.join(',')
}

async function doCreate() {
  creating.value = true
  createError.value = ''
  try {
    const res = await createUnit(collId.value, { values: { ...createValues } })
    if (res.data?.code === 0) {
      createVisible.value = false
      await reload(1)
    } else {
      createError.value = res.data?.message || '保存失败'
    }
  } catch (e: unknown) {
    const msg = (e as { response?: { data?: { message?: string } } })?.response?.data?.message
    createError.value = msg || '保存失败，请重试'
  } finally {
    creating.value = false
  }
}

// ---- 启停 / 删除 ----

async function toggleStatus(u: CollectUnit) {
  const next = u.status === 'active' ? 'disabled' : 'active'
  await updateUnit(collId.value, u.id, { status: next })
  await reload()
}

const confirmVisible = ref(false)
const pendingDelete = ref<CollectUnit | null>(null)

function remove(u: CollectUnit) {
  pendingDelete.value = u
  confirmVisible.value = true
}

async function doDelete() {
  if (!pendingDelete.value) return
  await deleteUnit(collId.value, pendingDelete.value.id)
  pendingDelete.value = null
  await reload()
}

// ---- 二维码 ----

const qrVisible = ref(false)
const qrUnit = ref<CollectUnit | null>(null)

function showQr(u: CollectUnit) {
  qrUnit.value = u
  qrVisible.value = true
}

/** 扫码地址：短码形式 /s/<code>，二维码只带它，换名字不用重印 */
function scanUrl(code: string) {
  // 飞牛网关下必须指向直连端口，详见 utils/scan-link.ts
  return buildScanUrl(code, servicePort.value)
}

function qrImage(code: string) {
  // 同 CollectLabelsView：<img src> 必须带 BASE_URL 前缀，否则飞牛网关下 404
  return `${import.meta.env.BASE_URL}api/collect/qrcode?text=${encodeURIComponent(scanUrl(code))}&size=640`
}

// ---- 二维码导出 ----
// 弹窗预览用 HTML 叠加名称；下载走 canvas 合成，保证名称与二维码在同一张图里，
// 直接就能打印或贴到产品上。
const qrWithLabel = ref(true)
const qrWithCode = ref(false)
const downloadingQr = ref(false)
const qrCardRef = ref<HTMLElement | null>(null)

// 下载分辨率：每边 640，名称区域另算，打印清晰度足够
const QR_EXPORT_SIZE = 640

async function downloadQr() {
  const u = qrUnit.value
  if (!u) return
  downloadingQr.value = true
  try {
    const img = await loadImage(qrImage(u.code))
    const label = qrWithLabel.value ? u.label : ''
    const codeText = qrWithCode.value ? u.code : ''

    // 画布高度 = 二维码 + 名称行 + 短码行 + 上下留白
    const padding = 40
    const labelFont = 34
    const codeFont = 22
    const labelH = label ? labelFont + 16 : 0
    const codeH = codeText ? codeFont + 12 : 0
    const canvas = document.createElement('canvas')
    canvas.width = QR_EXPORT_SIZE + padding * 2
    canvas.height = QR_EXPORT_SIZE + padding * 2 + labelH + codeH

    const ctx = canvas.getContext('2d')
    if (!ctx) return
    // 白底：二维码必须衬白才能扫，深色主题下也一样
    ctx.fillStyle = '#ffffff'
    ctx.fillRect(0, 0, canvas.width, canvas.height)
    ctx.drawImage(img, padding, padding, QR_EXPORT_SIZE, QR_EXPORT_SIZE)

    let y = padding + QR_EXPORT_SIZE + 8
    ctx.textAlign = 'center'
    ctx.fillStyle = '#111827'
    if (label) {
      ctx.font = `bold ${labelFont}px -apple-system, "PingFang SC", "Microsoft YaHei", sans-serif`
      ctx.fillText(label, canvas.width / 2, y + labelFont, canvas.width - padding * 2)
      y += labelH
    }
    if (codeText) {
      ctx.font = `${codeFont}px ui-monospace, Menlo, monospace`
      ctx.fillStyle = '#6b7280'
      ctx.fillText(codeText, canvas.width / 2, y + codeFont)
    }

    const a = document.createElement('a')
    a.href = canvas.toDataURL('image/png')
    // 文件名带组合名，批量下载时不至于混在一起
    const safe = (u.label || u.code).replace(/[\\/:*?"<>|]/g, '_')
    a.download = `二维码-${safe}.png`
    a.click()
  } catch {
    // 失败时保持弹窗，用户可改用截图
  } finally {
    downloadingQr.value = false
  }
}

// loadImage 等图片真正解码完再画，否则 drawImage 会得到空白
function loadImage(src: string): Promise<HTMLImageElement> {
  return new Promise((resolve, reject) => {
    const img = new Image()
    img.onload = () => resolve(img)
    img.onerror = () => reject(new Error('二维码加载失败'))
    img.src = src
  })
}

async function copyScanUrl(code: string) {
  await copyText(scanUrl(code))
}

function printLabels() {
  router.push(`/admin/collect/${collId.value}/labels`)
}
</script>
