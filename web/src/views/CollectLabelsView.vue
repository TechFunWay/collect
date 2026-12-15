<template>
  <div class="page-container animate-fade-in">
    <PageHeader title="打印二维码标签" :description="`把 ${units.length} 个维度组合的二维码排成标签页，直接打印裁切`">
      <template #actions>
        <button class="btn-secondary" @click="router.push(`/admin/collect/${collId}/units`)">返回维度</button>
      </template>
    </PageHeader>

    <div v-if="loading" class="text-sm text-muted-foreground py-16 text-center">加载中…</div>

    <template v-else>
      <!-- 排版选项 -->
      <div class="surface rounded-2xl p-4 mb-4 space-y-3">
        <div class="flex flex-wrap items-center gap-3">
          <label class="flex items-center gap-1.5 text-sm text-foreground">
            <span class="text-muted-foreground">纸张</span>
            <select v-model="paperKey" class="input-field !w-32 !py-1.5 cursor-pointer">
              <option v-for="p in PAPER_SIZES" :key="p.key" :value="p.key">{{ p.label }}</option>
            </select>
          </label>
          <label class="flex items-center gap-1.5 text-sm text-foreground">
            <span class="text-muted-foreground">每页</span>
            <select v-model="perPageKey" class="input-field !w-28 !py-1.5 cursor-pointer">
              <option value="auto">自动（{{ autoPerPage }} 个）</option>
              <option v-for="n in PER_PAGE_OPTIONS" :key="n" :value="String(n)">{{ n }} 个</option>
            </select>
          </label>
          <label class="flex items-center gap-1.5 text-sm text-foreground">
            <span class="text-muted-foreground">每行</span>
            <select v-model.number="perRow" class="input-field !w-20 !py-1.5 cursor-pointer" @change="markPerRowManual">
              <option v-for="n in [1, 2, 3, 4, 5, 6, 8].filter((n) => n <= maxPerRowForPaper)" :key="n" :value="n">{{ n }} 个</option>
            </select>
          </label>
          <label class="flex items-center gap-1.5 text-sm text-foreground">
            <span class="text-muted-foreground">二维码边长</span>
            <select v-model.number="qrSize" class="input-field !w-24 !py-1.5 cursor-pointer">
              <option :value="120">小 120px</option>
              <option :value="150">中 150px</option>
              <option :value="180">大 180px</option>
            </select>
          </label>
          <label class="inline-flex items-center gap-1.5 text-sm text-foreground cursor-pointer">
            <input v-model="showLabel" type="checkbox" class="accent-brand-600" />
            带名称
          </label>
          <label class="inline-flex items-center gap-1.5 text-sm text-foreground cursor-pointer">
            <input v-model="showCode" type="checkbox" class="accent-brand-600" />
            带短码
          </label>
          <label class="inline-flex items-center gap-1.5 text-sm text-foreground cursor-pointer">
            <input v-model="cutLines" type="checkbox" class="accent-brand-600" />
            显示裁切线
          </label>
          <div class="flex-1"></div>
          <span class="text-xs text-muted-foreground">共 {{ units.length }} 个 · {{ pageCount }} 页</span>
          <button
            class="btn-ghost !py-1.5"
            :disabled="downloading"
            :title="`浏览器逐个下载 PNG，共 ${units.length} 个，约需 ${Math.round(units.length * 0.35)} 秒；浏览器可能提示允许多文件下载`"
            @click="downloadPngs"
          >
            {{ downloading ? `下载中 ${downloadedCount}/${units.length}…` : '逐张下载 PNG' }}
          </button>
          <button class="btn-secondary !py-1.5" @click="printPage">打印当前页</button>
          <button class="btn-brand !py-1.5" @click="printAll">
            连续打印全部{{ units.length > perPageCount ? `（${pageCount} 页）` : '' }}
          </button>
        </div>

        <!-- 连续打印进度：几百个标签要分批渲染，避免一次性生成太多图片卡死 -->
        <div v-if="preparing" class="space-y-1.5">
          <div class="flex items-center gap-2 text-xs text-muted-foreground">
            <span>正在准备打印：{{ preparedCount }} / {{ units.length }}</span>
            <div class="flex-1 h-1.5 rounded-full bg-muted overflow-hidden">
              <div class="h-full bg-brand-600 transition-all" :style="{ width: (units.length ? (preparedCount / units.length) * 100 : 0) + '%' }"></div>
            </div>
          </div>
        </div>

        <!-- 二维码分批预取中：几百张要几秒，给个明确提示 -->
        <div v-if="qrLoading > 0" class="flex items-center gap-2 text-xs text-muted-foreground">
          <span>正在加载二维码：还剩 {{ qrLoading }} 张</span>
          <div class="flex-1 max-w-48 h-1.5 rounded-full bg-muted overflow-hidden">
            <div class="h-full bg-brand-600 transition-all" :style="{ width: (units.length ? ((units.length - qrLoading) / units.length) * 100 : 0) + '%' }"></div>
          </div>
        </div>

        <p class="text-xs text-muted-foreground">
          打印时选「实际大小」、关闭页眉页脚，{{ currentPaper.label }} 可完整容纳；建议用不干胶标签纸直接打印。
          <span v-if="units.length > 200" class="text-amber-600 dark:text-amber-400">
            数量较多（{{ units.length }} 个），连续打印会分批加载二维码，请耐心等待进度走完再点确定。
          </span>
        </p>
      </div>

      <!-- A4 预览（打印时只输出这块） -->
      <div class="overflow-auto bg-muted/40 rounded-2xl p-4">
        <div id="label-sheet" class="mx-auto bg-white text-black">
          <div
            v-for="(page, pi) in pages"
            :key="pi"
            class="label-page"
            :style="{ width: currentPaper.w + 'mm', height: currentPaper.h + 'mm', padding: pagePadMm + 'mm' }"
          >
            <div
              v-for="(u, ui) in page"
              :key="u.id"
              class="label-cell"
              :class="cutLines ? 'with-cut' : ''"
              :style="cellStyle"
            >
              <img :src="qrImage(u.code)" :alt="u.label" class="block" :style="{ width: actualQrSize + 'px', height: actualQrSize + 'px' }" />
              <p v-if="showLabel" class="label-name" :style="{ maxWidth: actualQrSize + 40 + 'px' }">{{ u.label }}</p>
              <p v-if="showCode" class="label-code">{{ u.code }}</p>
            </div>
          </div>
        </div>
      </div>
    </template>
  </div>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import PageHeader from '../components/PageHeader.vue'
import { listUnits, fetchQRCodeBlob, type CollectUnit } from '../api/collect'
import { buildScanUrl, preloadServicePort } from '../utils/scan-link'

const route = useRoute()
const router = useRouter()
const collId = computed(() => String(route.params.id || ''))

const loading = ref(true)
const units = ref<CollectUnit[]>([])
const perRow = ref(4)
// perRowManual：用户是否手动指定过「每行」。没手动指定过就跟随当前纸张的推荐值，
// 避免从小纸张切回大纸张时停在 1 个/行，把每页 20 个压成 5 个、页数虚增数倍。
// manualPerRow 记住手动指定的那个值：小纸张只是临时把它夹到能放下的个数，
// 切回大纸张要能回到 3 而不是永远留在 1。
const perRowManual = ref(false)
const manualPerRow = ref(0)
const qrSize = ref(150)
const showLabel = ref(true)
const showCode = ref(false)
const cutLines = ref(true)
const downloading = ref(false)
const preparing = ref(false)
const preparedCount = ref(0)
const downloadedCount = ref(0)

// 纸张尺寸（mm）。自定义尺寸也走同一套结构，方便以后加。
const PAPER_SIZES = [
  { key: 'a4', label: 'A4（210×297）', w: 210, h: 297 },
  { key: 'a3', label: 'A3（297×420）', w: 297, h: 420 },
  { key: 'a5', label: 'A5（148×210）', w: 148, h: 210 },
  { key: 'letter', label: 'Letter（216×279）', w: 216, h: 279 },
  { key: 'label50x30', label: '不干胶 50×30', w: 50, h: 30 },
  { key: 'label70x40', label: '不干胶 70×40', w: 70, h: 40 },
  { key: 'label100x50', label: '不干胶 100×50', w: 100, h: 50 },
]
const paperKey = ref('a4')
const currentPaper = computed(() => PAPER_SIZES.find((p) => p.key === paperKey.value) || PAPER_SIZES[0])

// 纸张宽度（mm）→ 合理的每行个数上限。
// 不干胶小标签（50mm 宽）放 4 个会让二维码缩到 20px 扫不出来，
// 所以窄纸自动降每行个数，宽纸才允许排更多。
const maxPerRowForPaper = computed(() => {
  const w = currentPaper.value.w
  if (w <= 60) return 1
  if (w <= 80) return 2
  if (w <= 120) return 3
  if (w <= 160) return 4
  if (w <= 220) return 6
  return 8
})

// 切纸张时的每行个数处理移到下面（依赖 pageW/pagePad），见 suggestedPerRow

// 用户手动改「每行」时记住这个选择，之后换纸张按它做上下限夹取。
function markPerRowManual(e: Event) {
  perRowManual.value = true
  manualPerRow.value = Number((e.target as HTMLSelectElement).value) || perRow.value
}

// 每页个数：auto 按尺寸算，其余按用户选。
const PER_PAGE_OPTIONS = [4, 6, 8, 10, 12, 15, 20, 24, 30, 40, 50, 60]
const perPageKey = ref('auto')

// 预览按 96dpi 折算像素（1mm ≈ 3.7795px），打印时靠 @page 与 mm 单位还原真实尺寸。
const MM_TO_PX = 3.7795

// 内边距按纸张自适应：大纸留 10mm 便于打印机边距，
// 小标签（50×30mm）留 10mm 就没地方放二维码了，压到 3mm。
const pagePadMm = computed(() => {
  const w = currentPaper.value.w
  const h = currentPaper.value.h
  if (w <= 60 || h <= 40) return 3
  if (w <= 120) return 6
  return 10
})

const pageW = computed(() => Math.round(currentPaper.value.w * MM_TO_PX))
const pageH = computed(() => Math.round(currentPaper.value.h * MM_TO_PX))
const pagePad = computed(() => Math.round(pagePadMm.value * MM_TO_PX))

const suggestedPerRow = computed(() => {
  const usable = pageW.value - pagePad.value * 2
  // 每格至少留 8px 间距，否则相邻二维码挨在一起不好裁切
  const cell = qrSize.value + 8
  return Math.max(1, Math.min(maxPerRowForPaper.value, Math.floor(usable / cell), 8))
})

// 切纸张：没手动指定过每行就跟随新纸张的推荐值（大纸张要能重新排开），
// 手动指定过则在「用户选的值」与该纸张允许的上限之间取小者，既尊重选择又不溢出。
watch(paperKey, () => {
  perRow.value = perRowManual.value
    ? Math.min(manualPerRow.value || perRow.value, maxPerRowForPaper.value)
    : suggestedPerRow.value
})

// 改二维码边长时同理：未手动指定每行就跟着重算推荐值
watch(qrSize, () => {
  if (!perRowManual.value) {
    perRow.value = suggestedPerRow.value
  } else {
    perRow.value = Math.min(manualPerRow.value || perRow.value, maxPerRowForPaper.value)
  }
})

const cellStyle = computed(() => {
  const w = (pageW.value - pagePad.value * 2) / perRow.value
  return { width: w + 'px' }
})

// 实际二维码边长：不能超过格子宽度，否则小标签（如 50×30mm 不干胶）会溢出纸张。
// 用户选的是「期望大小」，这里按纸张做上限收敛，保证永远放得下。
const actualQrSize = computed(() => {
  const cellW = (pageW.value - pagePad.value * 2) / perRow.value
  // 高度也要约束：不干胶 50×30mm 只有 30mm 高，
  // 二维码 + 名称 + 内边距必须塞进这一格，否则会被挤出纸张。
  const textH = (showLabel.value ? 22 : 0) + (showCode.value ? 16 : 0)
  const cellH = (pageH.value - pagePad.value * 2) / rowsPerPage.value - textH - 20
  const limit = Math.max(0, Math.min(cellW - 8, cellH))
  const minSize = currentPaper.value.w <= 60 ? 40 : 60
  // 纸张实在太小（连 minSize 都放不下）时退回 limit，宁可小也不要溢出
  return limit >= minSize ? Math.min(qrSize.value, Math.floor(limit)) : Math.max(20, Math.floor(limit))
})

// rowsPerPage：每页排几行。auto 时按纸张高度与二维码大小算，
// 手动指定每页个数时反推行数，保证二维码尺寸与排版一致。
const rowsPerPage = computed(() => {
  if (perPageKey.value !== 'auto') {
    const n = Math.max(1, Number(perPageKey.value))
    return Math.max(1, Math.ceil(n / perRow.value))
  }
  const textH = (showLabel.value ? 22 : 0) + (showCode.value ? 16 : 0)
  const cellH = qrSize.value + textH + 20
  return Math.max(1, Math.floor((pageH.value - pagePad.value * 2) / cellH))
})

// autoPerPage：按纸张尺寸、每行个数、二维码大小算出每页能放几个。
const autoPerPage = computed(() => {
  const cellW = (pageW.value - pagePad.value * 2) / perRow.value
  // 每格高度：二维码 + 名称/短码 + 内边距
  const extra = (showLabel.value ? 22 : 0) + (showCode.value ? 16 : 0)
  const cellH = actualQrSize.value + extra + 20
  const rows = Math.max(1, Math.floor((pageH.value - pagePad.value * 2) / cellH))
  return Math.max(1, Math.floor((pageW.value - pagePad.value * 2) / cellW)) * rows
})

// 实际每页个数：手动选了就用选的，但不超过 auto 上限（否则会被挤到下一页）。
const perPageCount = computed(() => {
  if (perPageKey.value === 'auto') return autoPerPage.value
  const n = Number(perPageKey.value)
  return Math.max(1, Math.min(n, autoPerPage.value))
})

// 兼容旧变量名（模板里还有 perPage 引用）
const perPage = perPageCount

const pageCount = computed(() => Math.max(1, Math.ceil(units.value.length / perPageCount.value)))

const pages = computed<CollectUnit[][]>(() => {
  const out: CollectUnit[][] = []
  const size = perPageCount.value
  for (let i = 0; i < units.value.length; i += size) {
    out.push(units.value.slice(i, i + size))
  }
  if (out.length === 0) out.push([])
  return out
})

function scanUrlOf(code: string) {
  // 飞牛网关下必须指向直连端口：网关拦未登录用户、飞牛主站又占了 /s/ 路由。
  // 详见 utils/scan-link.ts 的注释。
  return buildScanUrl(code, servicePort.value)
}

// 二维码图片走认证接口取 blob 再转 objectURL。
//
// 不能直接用 `<img src="/api/collect/qrcode?...">`：那个是公开接口，
// 有「每分钟 20 次」的 IP 限流，标签页一次几百张必然 429、整页空白。
// 用 axios 带 token 走认证接口，既避开限流也能正确带上网关前缀。
const qrBlobMap = ref<Record<string, string>>({})
const qrLoading = ref(0)
// 直连端口：网关下拼扫码地址要用（preloadServicePort 里取一次）
const servicePort = ref('')

function qrImage(code: string) {
  return qrBlobMap.value[code] || ''
}

/** 加载单个二维码，返回 objectURL（已存在则直接复用） */
async function loadQR(code: string): Promise<string> {
  if (qrBlobMap.value[code]) return qrBlobMap.value[code]
  const res = await fetchQRCodeBlob(scanUrlOf(code), 480)
  const url = URL.createObjectURL(res.data)
  qrBlobMap.value[code] = url
  return url
}

/** 并发受限地批量加载，避免几百个请求同时打出去 */
async function loadQRBatch(codes: string[], concurrency = 6, onProgress?: (done: number) => void) {
  let idx = 0
  let done = 0
  const worker = async () => {
    while (idx < codes.length) {
      const my = idx++
      try {
        await loadQR(codes[my])
      } catch {
        // 单张失败不影响其余
      }
      done++
      onProgress?.(done)
    }
  }
  await Promise.all(Array.from({ length: Math.min(concurrency, codes.length) }, worker))
}

async function loadAll() {
  // 一次取全部启用中的组合：标签打印要的是全量，分页反而碍事
  const res = await listUnits(collId.value, { page: 1, page_size: 200, status: 'active' })
  if (res.data?.code === 0) {
    const items = res.data.data.items || []
    const total = res.data.data.total || 0
    units.value = items
    // 超过单页上限时继续翻页取完
    let page = 1
    while (units.value.length < total) {
      page++
      const r2 = await listUnits(collId.value, { page, page_size: 200, status: 'active' })
      if (r2.data?.code !== 0) break
      const more = r2.data.data.items || []
      if (more.length === 0) break
      units.value = units.value.concat(more)
    }
  }
}

onMounted(async () => {
  try {
    // 先取直连端口，再拼二维码地址（顺序不能反，否则 URL 里缺端口）
    servicePort.value = await preloadServicePort()
    await loadAll()
  } finally {
    loading.value = false
  }
  // 组合拿到后就开始分批预取二维码，页面一打开就能看到图
  if (units.value.length) {
    qrLoading.value = units.value.length
    await loadQRBatch(units.value.map((u) => u.code), 6, (done) => {
      qrLoading.value = units.value.length - done
    })
    qrLoading.value = 0
  }
})

onBeforeUnmount(() => {
  // 释放 objectURL，避免反复进出页面累积内存
  for (const url of Object.values(qrBlobMap.value)) URL.revokeObjectURL(url)
  qrBlobMap.value = {}
})

/**
 * applyPageRule 打印前注入 @page { size: <纸张> }。
 *
 * scoped 样式里没法用 Vue 变量控制 @page 的 size（CSS 不读组件状态），
 * 只能在打印前动态插一条全局样式，打完再删掉。
 * 不这么做的话，选 A3 也会按 A4 输出，内容被裁掉。
 */
let pageStyleEl: HTMLStyleElement | null = null
function applyPageRule() {
  if (!pageStyleEl) {
    pageStyleEl = document.createElement('style')
    pageStyleEl.id = 'label-page-rule'
    document.head.appendChild(pageStyleEl)
  }
  const p = currentPaper.value
  pageStyleEl.textContent = `@media print { @page { size: ${p.w}mm ${p.h}mm; margin: 0; } }`
}

function printPage() {
  applyPageRule()
  window.print()
}

// printAll 连续打印：几百个标签时，一次性把所有 <img> 塞进 DOM 会让浏览器
// 同时发起几百个请求、解码几百张图，容易卡死或漏图。
//
// 做法是先按批把二维码预加载进浏览器缓存（进度可见），全部就绪后再调 window.print()，
// 这样打印时图片直接从缓存取，不会出现空白格。
async function printAll() {
  if (preparing.value) return
  // 数量不多就不折腾，直接打印
  if (units.value.length <= 60) {
    applyPageRule()
    window.print()
    return
  }
  preparing.value = true
  preparedCount.value = 0
  try {
    const BATCH = 20
    for (let i = 0; i < units.value.length; i += BATCH) {
      const batch = units.value.slice(i, i + BATCH)
      // 确保这一批的 blob 都在（页面打开时已预取过，这里只是兜底重试）
      await Promise.all(batch.map((u) => loadQR(u.code).catch(() => null)))
      preparedCount.value = Math.min(i + BATCH, units.value.length)
      // 让出主线程，界面能刷新进度条
      await new Promise((r) => setTimeout(r, 30))
    }
    // 再等一帧，确保图片都已解码进缓存
    await new Promise((r) => requestAnimationFrame(() => r(null)))
    applyPageRule()
    window.print()
  } finally {
    preparing.value = false
  }
}

// downloadPngs 逐个把二维码与名称用 canvas 合成成 PNG 触发浏览器下载。
// 不引 JSZip 之类新依赖，也不在后端拼 zip：逐张下载更简单也更稳，
// 因此按钮文案直说「逐张下载 PNG」，不再自称 ZIP（见 BUG-COLLECT-20261212-032）。
async function downloadPngs() {
  downloading.value = true
  downloadedCount.value = 0
  try {
    for (const u of units.value) {
      await downloadOne(u)
      downloadedCount.value += 1
      // 连续触发下载太快会被浏览器拦，稍作间隔
      await new Promise((r) => setTimeout(r, 350))
    }
  } finally {
    downloading.value = false
  }
}

function loadImage(src: string): Promise<HTMLImageElement> {
  return new Promise((resolve, reject) => {
    const img = new Image()
    img.onload = () => resolve(img)
    img.onerror = () => reject(new Error('二维码加载失败'))
    img.src = src
  })
}

async function downloadOne(u: CollectUnit) {
  try {
    const img = await loadImage(qrImage(u.code))
    const pad = 20
    const size = 480
    const labelH = showLabel.value ? 44 : 0
    const codeH = showCode.value ? 26 : 0
    const canvas = document.createElement('canvas')
    canvas.width = size + pad * 2
    canvas.height = size + pad * 2 + labelH + codeH
    const ctx = canvas.getContext('2d')
    if (!ctx) return
    ctx.fillStyle = '#ffffff'
    ctx.fillRect(0, 0, canvas.width, canvas.height)
    ctx.drawImage(img, pad, pad, size, size)
    let y = pad + size + 6
    ctx.textAlign = 'center'
    if (showLabel.value) {
      ctx.fillStyle = '#111827'
      ctx.font = 'bold 30px -apple-system, "PingFang SC", "Microsoft YaHei", sans-serif'
      ctx.fillText(u.label || u.code, canvas.width / 2, y + 30, canvas.width - pad * 2)
      y += labelH
    }
    if (showCode.value) {
      ctx.fillStyle = '#6b7280'
      ctx.font = '20px ui-monospace, Menlo, monospace'
      ctx.fillText(u.code, canvas.width / 2, y + 20)
    }
    const a = document.createElement('a')
    a.href = canvas.toDataURL('image/png')
    const safe = (u.label || u.code).replace(/[\\/:*?"<>|]/g, '_')
    a.download = `二维码-${safe}.png`
    a.click()
  } catch {
    // 单张失败不影响其余
  }
}
</script>

<style scoped>
/* 宽高与内边距由模板的行内 style 按所选纸张给，这里只管排版 */
.label-page {
  display: flex;
  flex-wrap: wrap;
  align-content: flex-start;
  box-sizing: border-box;
  background: #fff;
}
.label-cell {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: flex-start;
  padding: 6px 4px 10px;
  box-sizing: border-box;
}
/* 裁切线：用虚线边框提示剪裁位置 */
.label-cell.with-cut {
  outline: 1px dashed #d1d5db;
  outline-offset: -1px;
}
.label-name {
  margin-top: 4px;
  font-size: 13px;
  font-weight: 700;
  line-height: 1.25;
  text-align: center;
  word-break: break-word;
  color: #111827;
}
.label-code {
  margin-top: 1px;
  font-size: 10px;
  font-family: ui-monospace, Menlo, monospace;
  color: #6b7280;
}
@media print {
  /* 打印时只留标签页，隐藏侧栏/顶栏/工具栏 */
  :global(body) * {
    visibility: hidden;
  }
  #label-sheet, #label-sheet * {
    visibility: visible;
  }
  #label-sheet {
    position: absolute;
    left: 0;
    top: 0;
    margin: 0;
    background: #fff;
  }
  .label-page {
    page-break-after: always;
  }
  .label-page:last-child {
    page-break-after: auto;
  }
  /* @page 的 size 不能绑变量（CSS 里拿不到 Vue 状态），
     所以这里用 JS 在打印前动态注入一条 <style> 覆盖，见 applyPageRule() */
  @page {
    margin: 0;
  }
}
</style>
