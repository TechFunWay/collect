<template>
  <div class="page-container animate-fade-in">
    <PageHeader :title="isNew ? '新建搜集' : '编辑搜集'" :description="isNew ? '设计表单字段，创建后分享链接给队员填写。' : locked ? '已有提交：字段与判重设置已锁定，只能调整标题、说明与截止时间。' : '调整表单与填写设置。'">
      <template #actions>
        <button class="btn-secondary" @click="router.back()">取消</button>
        <button class="btn-brand" :disabled="saving" @click="save">{{ saving ? '保存中…' : '保存' }}</button>
      </template>
    </PageHeader>

    <div v-if="loading" class="text-sm text-muted-foreground py-16 text-center">加载中…</div>

    <div v-else class="grid grid-cols-1 xl:grid-cols-[1fr_320px] gap-5 items-start">
      <!-- 左侧：基本信息 + 字段设计器 -->
      <div class="space-y-5">
        <div v-if="saveError" class="rounded-xl bg-red-50 dark:bg-red-500/10 border border-red-200 dark:border-red-500/30 text-red-700 dark:text-red-300 text-sm px-4 py-3">
          {{ saveError }}
        </div>
        <div class="surface rounded-2xl p-5 sm:p-6 space-y-4">
          <div>
            <label class="block text-sm font-medium text-foreground mb-1.5">标题 <span class="text-red-500">*</span></label>
            <input v-model="form.title" class="input-field w-full" placeholder="例如：队员身份信息搜集" maxlength="120" />
          </div>
          <div>
            <label class="block text-sm font-medium text-foreground mb-1.5">说明</label>
            <textarea v-model="form.description" class="input-field w-full min-h-20" placeholder="告诉队员要填什么、注意事项（支持换行）"></textarea>
          </div>
        </div>

        <!-- 字段设计器 -->
        <div class="surface rounded-2xl p-5 sm:p-6">
          <div class="flex items-center justify-between mb-4">
            <h3 class="font-bold text-foreground">表单字段 <span class="text-sm font-normal text-muted-foreground">（{{ fields.length }}/50）</span></h3>
          </div>

          <div v-if="fields.length === 0" class="text-sm text-muted-foreground py-8 text-center rounded-xl border-2 border-dashed border-border">
            还没有字段，从右侧「添加字段」开始
          </div>

          <div v-else class="space-y-3" :class="locked ? 'opacity-60' : ''">
            <!-- 已有提交时字段被锁死，明确说明并禁用操作，
                 避免用户改了半天、保存才发现被后端丢弃 -->
            <div
              v-if="locked"
              class="rounded-xl border border-amber-300 dark:border-amber-500/40 bg-amber-50 dark:bg-amber-500/10 px-4 py-3 text-sm text-amber-800 dark:text-amber-300"
            >
              这个搜集已有提交，字段设置（含扫码维度、选项、判重）已锁定，不能再改。
              如需调整，请
              <RouterLink to="/admin/collect/edit/new" class="underline font-medium">新建一个搜集</RouterLink>
              表单。
            </div>
            <div
              v-for="(f, i) in fields"
              :key="f.uid"
              class="rounded-xl border border-border p-4 space-y-3"
              :class="locked ? 'pointer-events-none select-none' : ''"
            >
              <div class="flex items-center gap-2">
                <span class="w-6 h-6 rounded-lg bg-muted text-muted-foreground text-xs flex items-center justify-center shrink-0">{{ i + 1 }}</span>
                <input v-model="f.label" class="input-field flex-1 !py-1.5" placeholder="字段标签，例如：身份证号" maxlength="60" />
                <span class="badge shrink-0 bg-brand-50 dark:bg-brand-500/15 text-brand-700 dark:text-brand-300">{{ FIELD_TYPE_LABELS[f.type] }}</span>
                <div class="flex shrink-0">
                  <button class="p-1.5 text-muted-foreground hover:text-foreground disabled:opacity-30" :disabled="i === 0" title="上移" @click="moveField(i, -1)">
                    <svg class="w-4 h-4" fill="none" stroke="currentColor" viewBox="0 0 24 24"><path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M5 15l7-7 7 7"/></svg>
                  </button>
                  <button class="p-1.5 text-muted-foreground hover:text-foreground disabled:opacity-30" :disabled="i === fields.length - 1" title="下移" @click="moveField(i, 1)">
                    <svg class="w-4 h-4" fill="none" stroke="currentColor" viewBox="0 0 24 24"><path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M19 9l-7 7-7-7"/></svg>
                  </button>
                  <button class="p-1.5 text-red-500 hover:text-red-600" title="删除字段" @click="removeField(i)">
                    <svg class="w-4 h-4" fill="none" stroke="currentColor" viewBox="0 0 24 24"><path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M19 7l-.867 12.142A2 2 0 0116.138 21H7.862a2 2 0 01-1.995-1.858L5 7m5 4v6m4-6v6m1-10V4a1 1 0 00-1-1h-4a1 1 0 00-1 1v3M4 7h16"/></svg>
                  </button>
                </div>
              </div>

              <div class="flex flex-wrap items-center gap-x-5 gap-y-2 pl-8">
                <label v-if="f.type !== 'multiselect'" class="inline-flex items-center gap-1.5 text-sm text-foreground cursor-pointer">
                  <input v-model="f.required" type="checkbox" class="accent-brand-600" /> 必填
                </label>

                <template v-if="f.type === 'text' || f.type === 'textarea'">
                  <input v-model="f.placeholder" class="input-field flex-1 min-w-40 !py-1.5" placeholder="占位提示（可选）" maxlength="100" />
                </template>

                <template v-if="f.type === 'select' || f.type === 'multiselect'">
                  <!-- 选项来源：手填（少量）或关联数据集（成百上千个） -->
                  <div class="w-full pl-8 flex flex-wrap items-center gap-2">
                    <span class="text-xs text-muted-foreground">选项来源</span>
                    <select
                      :value="f.dataset_id || 0"
                      class="input-field !w-auto !py-1.5 text-xs cursor-pointer"
                      @change="onDatasetChange(f, ($event.target as HTMLSelectElement).value)"
                    >
                      <option :value="0">手填选项</option>
                      <option v-for="ds in datasets" :key="ds.id" :value="ds.id">
                        数据集：{{ ds.name }}（{{ ds.item_count }} 条）
                      </option>
                    </select>
                    <RouterLink v-if="datasets.length === 0" to="/admin/datasets" class="text-xs text-brand-600 dark:text-brand-400 hover:underline">
                      还没有数据集，去新建 →
                    </RouterLink>
                    <span v-if="f.dataset_id" class="text-xs text-verify">
                      已关联，共 {{ f.options.length }} 条选项
                    </span>
                  </div>

                  <!-- 关联数据集时：只展示摘要，不允许逐条改（改数据集本身） -->
                  <div v-if="f.dataset_id" class="w-full pl-8 space-y-1.5">
                    <div class="max-h-32 overflow-auto rounded-lg bg-muted/60 p-2 text-xs text-muted-foreground font-mono leading-relaxed">
                      {{ f.options.join('、') || '（数据集为空）' }}
                    </div>
                    <p class="text-xs text-muted-foreground">
                      选项来自数据集，改条目请去
                      <RouterLink to="/admin/datasets" class="text-brand-600 dark:text-brand-400 hover:underline">数据集管理</RouterLink>；
                      保存表单时会快照当时的条目。
                    </p>
                  </div>

                  <div v-else class="w-full space-y-2 pl-8">
                    <div v-for="(option, optionIndex) in f.options" :key="optionIndex" class="flex items-center gap-2">
                      <span class="w-5 shrink-0 text-right text-xs text-muted-foreground">{{ optionIndex + 1 }}.</span>
                      <input
                        v-model="f.options[optionIndex]"
                        class="input-field flex-1 min-w-0 !py-1.5"
                        :placeholder="`选项 ${optionIndex + 1}`"
                        maxlength="100"
                      />
                      <button
                        type="button"
                        class="icon-btn shrink-0 text-red-500 hover:text-red-600 hover:bg-red-50 dark:hover:bg-red-500/10"
                        title="删除选项"
                        @click="removeOption(f, optionIndex)"
                      >
                        <svg class="w-4 h-4" fill="none" stroke="currentColor" viewBox="0 0 24 24"><path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M19 7l-.867 12.142A2 2 0 0116.138 21H7.862a2 2 0 01-1.995-1.858L5 7m5 4v6m4-6v6m1-10V4a1 1 0 00-1-1h-4a1 1 0 00-1 1v3M4 7h16"/></svg>
                      </button>
                    </div>
                    <button
                      type="button"
                      class="inline-flex items-center gap-1 text-sm font-medium text-brand-600 dark:text-brand-400 hover:underline"
                      @click="addOption(f)"
                    >
                      <svg class="w-4 h-4" fill="none" stroke="currentColor" viewBox="0 0 24 24"><path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M12 5v14M5 12h14"/></svg>
                      添加选项
                    </button>
                  </div>
                </template>

                <template v-if="f.type === 'file'">
                  <label class="inline-flex items-center gap-1.5 text-sm text-foreground">
                    最多
                    <select v-model.number="f.max_files" class="input-field !w-16 !py-1">
                      <option :value="1">1</option>
                      <option :value="2">2</option>
                      <option :value="3">3</option>
                    </select>
                    个文件
                  </label>
                </template>

                <!-- 扫码维度：勾上后该字段的取值由二维码短码决定，一个表单可有多维度 -->
                <label
                  v-if="f.type !== 'file'"
                  class="inline-flex items-center gap-1.5 text-sm cursor-pointer"
                  :class="f.dimension ? 'text-brand-600 dark:text-brand-400 font-medium' : 'text-foreground'"
                >
                  <input v-model="f.dimension" type="checkbox" class="accent-brand-600" />
                  扫码维度
                </label>
                <label
                  v-if="f.dimension && f.type !== 'file'"
                  class="inline-flex items-center gap-1.5 text-sm text-foreground cursor-pointer"
                >
                  <input v-model="f.lock_on_scan" type="checkbox" class="accent-brand-600" />
                  扫码后锁定
                </label>

                <!-- 默认值：填写页打开就带出来的内容（附件不支持） -->
                <div v-if="f.type !== 'file'" class="flex w-full items-center gap-2 pl-8">
                  <span class="shrink-0 text-xs text-muted-foreground">默认值</span>
                  <select
                    v-if="f.type === 'select'"
                    v-model="f.default_value"
                    class="input-field flex-1 min-w-0 !py-1.5"
                  >
                    <option value="">不预填</option>
                    <option v-for="opt in usableOptions(f)" :key="opt" :value="opt">{{ opt }}</option>
                  </select>
                  <input
                    v-else
                    v-model="f.default_value"
                    class="input-field flex-1 min-w-0 !py-1.5"
                    :type="f.type === 'date' ? 'date' : 'text'"
                    :placeholder="defaultPlaceholder(f)"
                    maxlength="200"
                  />
                </div>
                <p v-if="f.type === 'multiselect' && f.default_value" class="w-full pl-8 text-xs text-muted-foreground">
                  多个默认选项用逗号分隔，例如：{{ usableOptions(f).slice(0, 2).join('，') || '选项一，选项二' }}
                </p>
              </div>
            </div>
          </div>

          <div class="flex flex-wrap gap-2 mt-4 pt-4 border-t border-border">
            <button
              v-for="t in addableTypes"
              :key="t"
              class="inline-flex items-center gap-1 px-2.5 py-1 rounded-xl border border-border text-[11px] text-foreground hover:border-brand-400 hover:text-brand-600 dark:hover:text-brand-400 transition-colors sm:gap-1.5 sm:px-3 sm:py-1.5 sm:text-sm"
              :disabled="t === 'file' && fileFieldCount >= 10"
              @click="addField(t)"
            >
              <svg class="w-4 h-4" fill="none" stroke="currentColor" viewBox="0 0 24 24"><path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" :d="FIELD_TYPE_ICONS[t]" /></svg>
              {{ FIELD_TYPE_LABELS[t] }}
            </button>
          </div>
        </div>
      </div>

      <!-- 右侧：填写设置 -->
      <div class="space-y-5">
        <div class="surface rounded-2xl p-5 space-y-4">
          <h3 class="font-bold text-foreground">填写设置</h3>

          <div>
            <label class="block text-sm font-medium text-foreground mb-1.5">截止时间</label>
            <input v-model="deadlineLocal" type="datetime-local" class="input-field w-full" />
            <p class="text-xs text-muted-foreground mt-1.5">留空表示不设截止；到期后自动拒绝提交</p>
          </div>

          <label class="flex items-start gap-2.5 cursor-pointer">
            <input v-model="form.allow_edit" type="checkbox" class="accent-brand-600 mt-0.5" />
            <span>
              <span class="text-sm font-medium text-foreground block">允许修改</span>
              <span class="text-xs text-muted-foreground">填写者提交后拿到修改码，可凭码修改自己的提交</span>
            </span>
          </label>

          <label class="flex items-start gap-2.5 cursor-pointer">
            <input v-model="form.require_review" type="checkbox" class="accent-brand-600 mt-0.5" />
            <span>
              <span class="text-sm font-medium text-foreground block">需要审核</span>
              <span class="text-xs text-muted-foreground">开启后新提交为「待审核」，要你逐条确认；关闭则提交即为「有效」</span>
            </span>
          </label>

          <div>
            <label class="block text-sm font-medium text-foreground mb-1.5">提交后提示 <span class="text-xs font-normal text-muted-foreground">（可选）</span></label>
            <textarea
              v-model="form.after_message"
              class="input-field w-full min-h-20"
              maxlength="500"
              placeholder="提交成功页展示给填写者的话，例如：收到！请于明天 8:00 前到东门集合（支持换行）"
            ></textarea>
          </div>
        </div>

        <div class="surface rounded-2xl p-5 space-y-4">
          <h3 class="font-bold text-foreground">重复写入控制</h3>
          <p class="text-xs text-muted-foreground">指定一个判重字段（如身份证号、设备编号），控制同一判重值重复提交时的行为。</p>

          <div>
            <label class="block text-sm font-medium text-foreground mb-1.5">判重字段</label>
            <select v-model="form.dedup_field" class="input-field w-full" :disabled="locked">
              <option value="">不判重</option>
              <option v-for="f in dedupableFields" :key="f.uid" :value="f.key || `uid:${f.uid}`">{{ f.label }}（{{ FIELD_TYPE_LABELS[f.type] }}）</option>
            </select>
          </div>

          <div v-if="form.dedup_field">
            <label class="block text-sm font-medium text-foreground mb-1.5">重复时</label>
            <div class="space-y-2">
              <label
                v-for="(label, s) in DEDUP_STRATEGY_LABELS"
                :key="s"
                class="flex items-start gap-2.5 p-2.5 rounded-xl border cursor-pointer transition-colors"
                :class="form.dedup_strategy === s ? 'border-brand-500 bg-brand-50/50 dark:bg-brand-500/10' : 'border-border'"
              >
                <input v-model="form.dedup_strategy" type="radio" :value="s" class="accent-brand-600 mt-0.5" :disabled="locked" />
                <span class="text-sm text-foreground">{{ label }}</span>
              </label>
            </div>
          </div>

          <!-- 判重范围：有维度字段时才给「按维度组合判重」，否则每个产品会互相判重 -->
          <div v-if="form.dedup_field && hasDimensionField" class="space-y-2">
            <label class="flex items-start gap-2.5 cursor-pointer">
              <input v-model="form.dedup_scope" type="checkbox" class="accent-brand-600 mt-0.5" :disabled="locked"
                :true-value="'unit'" :false-value="''" />
              <span class="text-sm text-foreground">
                按维度组合分别判重
                <span class="block text-xs text-muted-foreground mt-0.5">每个产品各自独立判重，否则第二个产品提交就会被当成重复</span>
              </span>
            </label>
            <label class="flex items-start gap-2.5 cursor-pointer">
              <input v-model="form.dedup_daily" type="checkbox" class="accent-brand-600 mt-0.5" :disabled="locked" />
              <span class="text-sm text-foreground">
                按天判重
                <span class="block text-xs text-muted-foreground mt-0.5">同一组合每天只允许一条，第二天可以再交</span>
              </span>
            </label>
          </div>
        </div>
      </div>

      <!-- 底部保存：字段较多时填到底部即可直接保存，无需滚回顶部 -->
      <div class="sticky bottom-3 z-20 mt-5">
        <div class="surface rounded-2xl p-3 shadow-card flex items-center justify-between gap-3">
          <p class="hidden sm:block text-xs text-muted-foreground">表单填写完成后，请及时保存设置</p>
          <button class="btn-brand w-full sm:w-auto sm:min-w-32" :disabled="saving" @click="save">
            {{ saving ? '保存中…' : '保存表单' }}
          </button>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import PageHeader from '../components/PageHeader.vue'
import {
  createCollection,
  getCollection,
  getDataset,
  listDatasets,
  type Dataset,
  updateCollection,
  FIELD_TYPE_LABELS,
  FIELD_TYPE_ICONS,
  DEDUP_STRATEGY_LABELS,
  type CollectField,
  type DedupStrategy,
  type FieldType,
} from '../api/collect'

interface DesignField extends CollectField {
  uid: number
  max_files: number
  placeholder: string
  options: string[]
  default_value: string
  dimension: boolean
  lock_on_scan: boolean
  dataset_id: number
}

const route = useRoute()
const router = useRouter()

const isNew = computed(() => !route.params.id || route.params.id === 'new')
const collId = computed(() => String(route.params.id ?? 'new'))

const loading = ref(!isNew.value)
const saving = ref(false)
const locked = ref(false)
const deadlineLocal = ref('')

const form = reactive({
  title: '',
  description: '',
  allow_edit: true,
  require_review: true,
  dedup_field: '',
  dedup_strategy: 'allow' as DedupStrategy,
  dedup_scope: '' as '' | 'unit',
  dedup_daily: false,
  after_message: '',
})

// 有维度字段时才提供「按维度组合判重」选项
const hasDimensionField = computed(() => fields.value.some((f) => f.dimension))

// 可用数据集列表（字段选项可关联它们）
const datasets = ref<Dataset[]>([])

/** 切换选项来源：选数据集就把条目拉过来填进 options，选手填就保留当前内容 */
async function onDatasetChange(f: DesignField, raw: string | number) {
  const id = Number(raw) || 0
  f.dataset_id = id
  if (id === 0) {
    // 回到手填：保留现有选项，用户可继续编辑
    return
  }
  try {
    const res = await getDataset(id)
    if (res.data?.code === 0) {
      f.options = res.data.data.items || []
    }
  } catch {
    // 拉取失败时保持原样，保存时后端还会再快照一次
  }
}

let uidSeq = 1
const fields = ref<DesignField[]>([])
// originalFields 加载时的字段快照，用于判断「已有提交」时用户是否改了字段
const originalFields = ref<CollectField[]>([])
const saveError = ref('')

const addableTypes: FieldType[] = ['text', 'textarea', 'number', 'date', 'select', 'multiselect', 'file', 'phone', 'idcard']

const fileFieldCount = computed(() => fields.value.filter((f) => f.type === 'file').length)
const dedupableFields = computed(() => fields.value.filter((f) => !['file', 'textarea', 'multiselect'].includes(f.type)))

function addField(type: FieldType) {
  const defaults: Partial<Record<FieldType, string>> = { phone: '手机号', idcard: '身份证号' }
  fields.value.push({
    uid: uidSeq++,
    key: '',
    label: defaults[type] || '',
    type,
    required: false,
    placeholder: '',
    options: type === 'select' || type === 'multiselect' ? [''] : undefined,
    max_files: 1,
    default_value: '',
    dimension: false,
    lock_on_scan: true,
    dataset_id: 0,
  } as DesignField)
}

// 选项框里可能有没填完的空选项，默认值下拉只列填好的。
function usableOptions(f: DesignField): string[] {
  return (f.options || []).map((o) => o.trim()).filter(Boolean)
}

function defaultPlaceholder(f: DesignField): string {
  switch (f.type) {
    case 'number': return '留空则不预填，例如：1'
    case 'phone': return '留空则不预填，例如：13800138000'
    case 'idcard': return '留空则不预填，18 位身份证号'
    default: return '留空则不预填'
  }
}

function removeField(i: number) {
  fields.value.splice(i, 1)
}

function moveField(i: number, dir: number) {
  const j = i + dir
  if (j < 0 || j >= fields.value.length) return
  const arr = fields.value
  ;[arr[i], arr[j]] = [arr[j], arr[i]]
}

function addOption(field: DesignField) {
  field.options.push('')
}

function removeOption(field: DesignField, index: number) {
  field.options.splice(index, 1)
}

async function load() {
  if (isNew.value) {
    // 新建默认给两个常用字段，降低上手成本
    addField('text')
    fields.value[0].label = '姓名'
    fields.value[0].required = true
    addField('text')
    fields.value[1].label = '联系方式'
    loading.value = false
    return
  }
  loading.value = true
  try {
    const res = await getCollection(collId.value)
    if (res.data?.code === 0) {
      const data = res.data.data
      form.title = data.title
      form.description = data.description
      form.allow_edit = data.allow_edit
      // 老数据没有这个字段时按「需要审核」处理，保持原有行为。
      form.require_review = data.require_review !== false
      form.dedup_field = data.dedup_field || ''
      form.dedup_strategy = data.dedup_strategy || 'allow'
      form.dedup_scope = data.dedup_scope === 'unit' ? 'unit' : ''
      form.dedup_daily = !!data.dedup_daily
      form.after_message = data.after_message || ''
      deadlineLocal.value = data.deadline ? toLocalInput(data.deadline) : ''
      locked.value = (data.response_count || 0) > 0
      fields.value = (data.fields || []).map((f: CollectField) => ({
        uid: uidSeq++,
        key: f.key,
        label: f.label,
        type: f.type,
        required: !!f.required,
        placeholder: f.placeholder || '',
        options: f.options?.length ? f.options : (f.type === 'select' || f.type === 'multiselect' ? [''] : undefined),
        max_files: f.max_files || 1,
        default_value: f.default_value || '',
        dimension: !!f.dimension,
        lock_on_scan: f.lock_on_scan !== false,
        dataset_id: f.dataset_id || 0,
      }))
      // 存一份原始快照，用于「已有提交」时判断字段是否被改动
      originalFields.value = JSON.parse(JSON.stringify(fields.value))
    }
  } finally {
    loading.value = false
  }
}

function toLocalInput(iso: string) {
  const d = new Date(iso)
  const pad = (n: number) => String(n).padStart(2, '0')
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}T${pad(d.getHours())}:${pad(d.getMinutes())}`
}

async function save() {
  saveError.value = ''
  if (!form.title.trim()) {
    saveError.value = '请填写标题'
    return
  }
  if (fields.value.length === 0) {
    saveError.value = '至少需要一个字段'
    return
  }
  for (const f of fields.value) {
    if (!f.label.trim()) {
      saveError.value = '每个字段都需要标签'
      return
    }
    if (f.type === 'select' || f.type === 'multiselect') {
      f.options = f.options.map((option) => option.trim()).filter(Boolean)
      if (f.options.length === 0) {
        saveError.value = `「${f.label}」需要至少一个选项`
        return
      }
    }
  }

  const deadline = deadlineLocal.value ? new Date(deadlineLocal.value).toISOString() : null
  const payloadFields: CollectField[] = fields.value.map((f) => ({
    key: f.key || '',
    label: f.label.trim(),
    type: f.type,
    required: f.required,
    placeholder: f.placeholder.trim() || undefined,
    options: f.type === 'select' || f.type === 'multiselect' ? f.options : undefined,
    max_files: f.type === 'file' ? f.max_files : undefined,
    default_value: f.type === 'file' ? undefined : (f.default_value?.trim() || undefined),
    // 附件不能当维度（后端也会拒），这里一并挡掉避免来回报错
    dimension: f.type === 'file' ? undefined : (f.dimension || undefined),
    lock_on_scan: f.type === 'file' || !f.dimension ? undefined : f.lock_on_scan,
    dataset_id: f.dataset_id || undefined,
  }))
  // 新建字段的 key 由后端生成；判重字段若是新建字段（以 uid: 前缀识别），
  // 用其保存后返回的真实 key 回填。先以 uid 占位，创建成功后再一次性更新。
  let dedupField = form.dedup_field
  let dedupUid = ''
  if (dedupField.startsWith('uid:')) {
    dedupUid = dedupField.slice(4)
    dedupField = ''
  }

  saving.value = true
  try {
    if (isNew.value) {
      const res = await createCollection({
        title: form.title.trim(),
        description: form.description,
        fields: payloadFields,
        deadline,
        allow_edit: form.allow_edit,
        require_review: form.require_review,
        dedup_field: dedupField,
        dedup_strategy: form.dedup_strategy,
        dedup_scope: form.dedup_scope,
        dedup_daily: form.dedup_daily,
        after_message: form.after_message,
      })
      if (res.data?.code === 0) {
        // 新建字段的判重 key 由后端生成；用返回的 fields 按 uid 找到真实 key 回填
        if (dedupUid) {
          const createdFields: CollectField[] = res.data.data.fields || []
          const target = createdFields[fields.value.findIndex((f) => String(f.uid) === dedupUid)]
          if (target?.key) {
            const dedupRes = await updateCollection(res.data.data.id, {
              title: form.title.trim(),
              description: form.description,
              fields: createdFields,
              deadline,
              allow_edit: form.allow_edit,
              require_review: form.require_review,
              dedup_field: target.key,
              dedup_strategy: form.dedup_strategy,
        dedup_scope: form.dedup_scope,
        dedup_daily: form.dedup_daily,
              after_message: form.after_message,
            })
            if (dedupRes.data?.code !== 0) {
              saveError.value = dedupRes.data?.message || '判重设置保存失败'
              return
            }
          }
        }
        // 新建完直接进表单详情页：那里有「分享」按钮，
        // 紧接着就能把链接发给队员，不用先去搜集明细里找。
        router.replace({ name: 'CollectResponses', params: { id: String(res.data.data.id) } })
        return
      }
      saveError.value = res.data?.message || '创建失败'
    } else {
      const payload: Record<string, unknown> = {
        title: form.title.trim(),
        description: form.description,
        deadline,
        allow_edit: form.allow_edit,
        require_review: form.require_review,
        after_message: form.after_message,
      }
      // 已有提交时字段定义被锁死，后端会直接拒绝。
      //
      // 关键：这里不能静默跳过——早先的写法是锁定时干脆不提交 fields，
      // 页面照样跳回详情页、看起来「保存成功」，但用户的改动（比如勾选
      // 扫码维度）全丢了，要重新进编辑页才发现没生效。
      // 现在改为明确告知：字段有改动就报错并拦住，只允许改标题/说明等。
      if (locked.value) {
        if (fieldsChanged()) {
          saveError.value =
            '已有提交，字段设置不能再改。如需调整扫码维度等字段设置，请新建一个搜集表单。'
          return
        }
      } else {
        payload.fields = payloadFields
        payload.dedup_field = dedupField
        payload.dedup_strategy = form.dedup_strategy
      }
      const res = await updateCollection(collId.value, payload)
      if (res.data?.code === 0) {
        // 保存后同样回表单详情页，与新建后的落点一致。
        router.replace({ name: 'CollectResponses', params: { id: String(collId.value) } })
        return
      }
      saveError.value = res.data?.message || '保存失败'
    }
  } finally {
    saving.value = false
  }
}

// fieldsChanged 判断字段定义相对加载时是否有改动。
//
// 只比较真正影响提交含义的部分：标签、类型、必填、选项、维度、锁定、数据集、
// 默认值、占位提示、附件数。用来在「已有提交」的表单上拦住字段修改，
// 避免用户以为保存成功、实际被后端丢弃。
function fieldsChanged(): boolean {
  const snap = originalFields.value
  if (snap.length !== fields.value.length) return true
  const pick = (f: DesignField | CollectField) =>
    JSON.stringify({
      label: String((f as DesignField).label ?? '').trim(),
      type: (f as DesignField).type,
      required: !!(f as DesignField).required,
      options: ((f as DesignField).options || []).map((o: string) => o.trim()).filter(Boolean),
      dimension: !!(f as DesignField).dimension,
      lock_on_scan: (f as DesignField).lock_on_scan !== false,
      dataset_id: (f as DesignField).dataset_id || 0,
      default_value: (f as DesignField).default_value ?? '',
      placeholder: String((f as DesignField).placeholder ?? '').trim(),
      max_files: (f as DesignField).max_files || 0,
    })
  for (let i = 0; i < snap.length; i++) {
    if (pick(snap[i]) !== pick(fields.value[i])) return true
  }
  return false
}

onMounted(async () => {
  await Promise.all([load(), loadDatasets()])
})

/** 加载数据集列表，供字段的「选项来源」下拉使用。 */
async function loadDatasets() {
  try {
    const res = await listDatasets({ page: 1, page_size: 100 })
    if (res.data?.code === 0) {
      datasets.value = res.data.data.items || []
    }
  } catch {
    // 数据集加载失败不影响表单编辑，下拉里只显示「手填选项」
  }
}
</script>
