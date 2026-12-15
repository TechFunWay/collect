<template>
  <div class="public-form-shell min-h-screen bg-background">
    <!-- 顶栏 -->
    <header class="sticky top-0 z-20 bg-surface/90 backdrop-blur border-b border-border">
      <div class="max-w-2xl mx-auto px-4 h-14 flex items-center gap-2.5">
        <div class="w-8 h-8 rounded-lg bg-brand-gradient flex items-center justify-center shadow-glow shrink-0">
          <svg class="w-5 h-5 text-white" fill="none" stroke="currentColor" viewBox="0 0 24 24"><path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M9 5H7a2 2 0 00-2 2v12a2 2 0 002 2h10a2 2 0 002-2V7a2 2 0 00-2-2h-2M9 5a2 2 0 002 2h2a2 2 0 002-2M9 5a2 2 0 012-2h2a2 2 0 012 2m-3 7h3m-3 4h3m-6-4h.01M9 16h.01"/></svg>
        </div>
        <span class="font-display font-bold text-foreground">搜集通</span>
        <span v-if="editMode" class="ml-auto text-xs px-2 py-0.5 rounded-full bg-brand-50 dark:bg-brand-500/15 text-brand-700 dark:text-brand-300 font-medium">修改我的提交</span>
      </div>
    </header>

    <main class="max-w-2xl mx-auto px-4 py-6 pb-28">
      <!-- 加载中 -->
      <div v-if="loading" class="text-sm text-muted-foreground py-20 text-center">加载中…</div>

      <!-- 链接失效 -->
      <div v-else-if="notFound" class="surface rounded-2xl p-10 text-center">
        <p class="text-lg font-bold text-foreground">链接已失效</p>
        <p class="text-sm text-muted-foreground mt-2">搜集不存在或分享链接已被重置，请联系组织者获取新链接。</p>
      </div>

      <template v-else-if="form">
        <!-- 扫码进入：明确告诉队员现在填的是哪个组合，避免贴错标签填错产品 -->
        <div v-if="isScanMode && unitLabel && !submitted" class="rounded-xl bg-brand-50 dark:bg-brand-500/10 border border-brand-100 dark:border-brand-500/20 px-4 py-3 mb-4">
          <p class="text-xs text-muted-foreground">你正在填写</p>
          <p class="text-base font-bold text-brand-700 dark:text-brand-300 mt-0.5">{{ unitLabel }}</p>
        </div>

        <!-- 已提交成功页 -->
        <div v-if="submitted" class="surface rounded-2xl p-8 text-center animate-fade-in">
          <div class="w-14 h-14 mx-auto rounded-full bg-brand-gradient flex items-center justify-center shadow-glow">
            <svg class="w-8 h-8 text-white" fill="none" stroke="currentColor" viewBox="0 0 24 24"><path stroke-linecap="round" stroke-linejoin="round" stroke-width="2.5" d="M5 13l4 4L19 7"/></svg>
          </div>
          <h2 class="text-xl font-bold text-foreground mt-4">提交成功！</h2>
          <p class="text-sm text-muted-foreground mt-1">你的信息已经送达组织者。</p>
          <div v-if="form.after_message" class="mt-4 rounded-xl bg-brand-50 dark:bg-brand-500/10 border border-brand-100 dark:border-brand-500/20 px-4 py-3 text-left">
            <p class="text-sm text-foreground whitespace-pre-wrap">{{ form.after_message }}</p>
          </div>

          <div v-if="form.allow_edit || form.require_review" class="mt-6 rounded-xl bg-muted p-4 text-left">
            <p class="text-sm font-medium text-foreground">{{ canModify ? '想修改？记住这串修改码：' : '记住这串查看码：' }}</p>
            <p class="mt-2 text-center text-3xl font-display font-extrabold tracking-[0.3em] text-brand-600 dark:text-brand-400 select-all">{{ editCode }}</p>
            <p class="text-xs text-muted-foreground mt-3">
              <template v-if="canModify">把当前页面链接分享给自己（或收藏本页），打开后凭修改码即可查看并修改这次提交；也可以把修改码连同链接一起告诉组织者代为修改。</template>
              <template v-else>这次提交已直接生效，凭这串查看码可以查看自己填过的内容（组织者未开放修改，如需变更请联系组织者）。把当前页面链接收藏起来，下次打开输入查看码即可。</template>
            </p>
            <button type="button" class="btn-brand w-full mt-3" @click="copyEditLink">{{ canModify ? '复制我的填写链接' : '复制我的查看链接' }}</button>
          </div>

          <button v-if="!editMode" type="button" class="btn-secondary mt-6 !px-6" @click="submitted = false; loadForm()">再填一份</button>
        </div>

        <!-- 表单 -->
        <template v-else>
          <div class="mb-5">
            <h1 class="text-xl sm:text-2xl font-display font-bold text-foreground">{{ form.title }}</h1>
            <p v-if="form.description" class="text-sm text-muted-foreground mt-2 whitespace-pre-wrap">{{ form.description }}</p>
            <div class="flex flex-wrap items-center gap-2 mt-3">
              <span class="badge bg-brand-50 dark:bg-brand-500/15 text-brand-700 dark:text-brand-300">收集中</span>
              <span v-if="form.deadline" class="text-xs text-muted-foreground">截止 {{ formatDeadline }}</span>
            </div>
          </div>

          <div v-if="banner" class="rounded-xl bg-amber-50 dark:bg-amber-500/10 border border-amber-200 dark:border-amber-500/30 text-amber-800 dark:text-amber-300 text-sm px-4 py-3 mb-4">
            {{ banner }}
          </div>
          <div v-if="loadError" class="rounded-xl bg-red-50 dark:bg-red-500/10 border border-red-200 dark:border-red-500/30 text-red-700 dark:text-red-300 text-sm px-4 py-3 mb-4">
            {{ loadError }}
          </div>

          <div v-if="editMode && recordStatus === 'invalid' && reviewNote" class="rounded-xl bg-red-50 dark:bg-red-500/10 border border-red-200 dark:border-red-500/30 px-4 py-3 mb-4">
            <p class="text-sm font-semibold text-red-700 dark:text-red-300 mb-1">驳回原因</p>
            <p class="text-sm text-red-700 dark:text-red-300 whitespace-pre-wrap break-all">{{ reviewNote }}</p>
            <p class="text-xs text-red-600 dark:text-red-400 mt-2">请根据驳回说明修改后重新提交，修改后会重新进入待审核。</p>
          </div>

          <div v-if="locked" class="surface rounded-2xl p-8 text-center">
            <p class="text-lg font-bold text-foreground">该提交已生效</p>
            <p class="text-sm text-muted-foreground mt-2">已生效的记录不能再修改，只能查看；如需变更请联系组织者。</p>
          </div>

          <div v-else class="space-y-4">
            <div v-if="readOnly" class="rounded-xl bg-brand-50 dark:bg-brand-500/10 border border-brand-100 dark:border-brand-500/20 px-4 py-3">
              <p class="text-sm font-medium text-foreground">以下是你的提交内容（只读）</p>
              <p class="text-xs text-muted-foreground mt-1">{{ form.allow_edit ? '这次提交已生效，内容不能再修改；如需变更请联系组织者。' : '组织者未开放修改，内容不能再修改；如需变更请联系组织者。' }}</p>
            </div>
            <form class="surface rounded-2xl p-5 sm:p-6 space-y-5" @submit.prevent="submit">
              <fieldset :disabled="readOnly" class="space-y-5 border-0 p-0 m-0">
                <FieldRenderer
                  v-for="f in form.fields"
                  :key="f.key"
                  :ref="(el) => (rendererRefs[f.key] = el as InstanceType<typeof FieldRenderer>)"
                  :field="f"
                  :token="token"
                  :edit-code="code"
                  :locked="isLockedByScan(f.key)"
                  v-model="localValues[f.key]"
                />
              </fieldset>

              <p v-if="submitError" class="text-sm text-red-500">{{ submitError }}</p>

              <button v-if="!readOnly" type="submit" class="btn-brand w-full !py-3 text-base" :disabled="busy || (form.status !== 'open' && !editMode)">
                <span v-if="busy">{{ editMode ? '保存中…' : '提交中…' }}</span>
                <span v-else-if="editMode">保存修改</span>
                <span v-else>提交</span>
              </button>
            </form>
          </div>
        </template>
      </template>
    </main>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { useRoute } from 'vue-router'
import FieldRenderer from '../components/collect/FieldRenderer.vue'
import { formatDateTime } from '../utils/datetime'
import { copyText } from '../utils/clipboard'
import {
  getPublicForm,
  getMyResponse,
  submitPublicForm,
  getScanForm,
  submitScanForm,
  updateScanMine,
  updateMyResponse,
  type FileRef,
  type PublicForm,
  type RecordStatus,
} from '../api/collect'

const route = useRoute()
const token = computed(() => String(route.params.token || ''))
// 短码扫码入口：/s/<code>。短码模式下表单与预填值都由服务端按短码反查给出。
const scanCode = computed(() => String(route.params.code || ''))
const isScanMode = computed(() => !!scanCode.value)
// 扫码时需锁定的字段（维度字段，默认锁定）
const lockedFields = ref<string[]>([])
const code = computed(() => String(route.query.code || ''))

const loading = ref(true)
const notFound = ref(false)
const form = ref<PublicForm | null>(null)
const localValues = reactive<Record<string, unknown>>({})
const rendererRefs = reactive<Record<string, InstanceType<typeof FieldRenderer> | null>>({})

const editMode = ref(false)
const submitted = ref(false)
const editCode = ref('')
const submitError = ref('')
const loadError = ref('')
const busy = ref(false)
const recordStatus = ref<RecordStatus | ''>('')
const reviewNote = ref('')
const locked = ref(false)
/** 只读查看模式：凭码回填了内容但不允许保存 */
const readOnly = ref(false)

// 提交成功后能不能凭码改：搜集要开放修改；需要审核时，有效记录已人工确认过不能再改。
// 免审核的搜集提交即为有效，但只要组织者没关「允许修改」，填写者可以一直改。
const canModify = computed(() => {
  if (!form.value?.allow_edit) return false
  if (!form.value?.require_review) return true
  return normalizeStatus(recordStatus.value) !== 'valid'
})

const banner = computed(() => {
  if (readOnly.value) {
    return form.value?.allow_edit ? '只读查看：这次提交已生效，内容不能再修改。' : '只读查看：组织者未开放修改，内容不能再修改。'
  }
  if (!form.value) return ''
  if (form.value.status === 'closed') return '组织者已关闭这个搜集，无法再提交。'
  if (form.value.status === 'expired') return '已过截止时间，无法再提交。'
  if (editMode.value && form.value.status !== 'open') return '搜集已关闭/截止，你仍可修改自己已提交的内容。'
  return ''
})

const formatDeadline = computed(() => {
  if (!form.value?.deadline) return ''
  return formatDateTime(form.value.deadline)
})

async function loadForm() {
  loading.value = true
  notFound.value = false
  loadError.value = ''
  locked.value = false
  recordStatus.value = ''
  reviewNote.value = ''
  try {
    const res = isScanMode.value
      ? await getScanForm(scanCode.value)
      : await getPublicForm(token.value)
    if (res.data?.code === 0) {
      const data = res.data.data
      form.value = data
      // 短码模式带回维度组合与锁定字段
      unitLabel.value = data.unit_label || ''
      lockedFields.value = data.locked_fields || []
      if (isScanMode.value) tokenForSubmit.value = data.token || ''
      if (code.value) {
        editMode.value = true
        await loadMine()
      } else {
        // 新填写：先铺设计时的默认值，再用扫码维度值覆盖（维度优先级最高）。
        applyDefaults()
        applyScanPrefill(data.prefill)
      }
    } else {
      notFound.value = true
    }
  } catch (err: unknown) {
    const resp = (err as { response?: { status?: number } })?.response
    notFound.value = resp?.status === 404
    if (!notFound.value) loadError.value = '加载失败，请刷新重试'
  } finally {
    loading.value = false
  }
}

// 扫码模式下的展示信息：维度组合名，以及真实 token（提交时仍走 token 接口）
const unitLabel = ref('')
const tokenForSubmit = ref('')

// applyScanPrefill 把扫码维度值铺到表单初值上，覆盖默认值。
function applyScanPrefill(prefill?: Record<string, unknown>) {
  if (!prefill) return
  for (const [key, raw] of Object.entries(prefill)) {
    if (raw === null || raw === undefined) continue
    const f = (form.value?.fields || []).find((x) => x.key === key)
    if (!f) continue
    if (f.type === 'multiselect') {
      localValues[key] = Array.isArray(raw) ? raw : String(raw).split(/[,，]/).map((s) => s.trim()).filter(Boolean)
    } else if (f.type === 'number') {
      const n = Number(raw)
      localValues[key] = Number.isNaN(n) ? raw : n
    } else {
      localValues[key] = raw
    }
  }
}

/** 该字段是否因扫码而锁定（只读） */
function isLockedByScan(key: string) {
  return isScanMode.value && lockedFields.value.includes(key)
}

// applyDefaults 把字段定义里的 default_value 铺到表单初值上。
// 多选拆成数组，数字转 number；附件不支持默认值。
function applyDefaults() {
  for (const f of form.value?.fields || []) {
    if (f.type === 'file') continue
    const raw = (f.default_value || '').trim()
    if (!raw) continue
    if (f.type === 'multiselect') {
      const picked = raw.split(/[,，]/).map((s) => s.trim()).filter(Boolean)
      localValues[f.key] = picked
    } else if (f.type === 'number') {
      const n = Number(raw)
      localValues[f.key] = Number.isNaN(n) ? raw : n
    } else {
      localValues[f.key] = raw
    }
  }
}

async function loadMine() {
  try {
    const res = await getMyResponse(token.value, code.value)
    if (res.data?.code === 0) {
      const data = res.data.data
      recordStatus.value = data.status || ''
      reviewNote.value = data.review_note || ''
      // 只读的两种情形：
      // 1. 组织者关掉了「允许修改」——谁来都不能改，只能看；
      // 2. 需审核的搜集里记录已是有效（人工确认过），冻结。
      // 免审核的搜集，有效只是默认结果，只要还开着「允许修改」就能一直改。
      const reviewLocked = normalizeStatus(data.status) === 'valid' && !!form.value?.require_review
      readOnly.value = !form.value?.allow_edit || reviewLocked
      if (readOnly.value) locked.value = false
      // 服务端返回的值直接回填；附件字段换成 {key,name,size} 供编辑。
      for (const f of data.fields || []) {
        const v = data.values?.[f.key]
        if (f.type === 'file') {
          localValues[f.key] = (data.attachments || [])
            .filter((a: { field_key: string }) => a.field_key === f.key)
            .map((a: { id: number; name: string; field_key: string; size: number }) => ({
              key: `att:${a.id}`,
              name: a.name,
              size: a.size,
            }))
        } else {
          localValues[f.key] = v ?? (f.type === 'multiselect' ? [] : '')
        }
      }
    } else {
      loadError.value = res.data?.message || '修改码不正确'
    }
  } catch (err: unknown) {
    const resp = (err as { response?: { status?: number; data?: { message?: string } } })?.response
    if (resp?.status === 403) {
      locked.value = true
      loadError.value = ''
    } else {
      loadError.value = resp?.data?.message || '凭修改码取回提交失败'
    }
  }
}

async function submit() {
  if (!form.value) return
  submitError.value = ''

  // 客户端必填预检（服务端仍会校验）。
  for (const f of form.value.fields) {
    const v = localValues[f.key]
    if (f.required) {
      if (f.type === 'multiselect' || f.type === 'file') {
        if (!Array.isArray(v) || v.length === 0) {
          submitError.value = `请填写「${f.label}」`
          return
        }
      } else if (v === undefined || v === null || String(v).trim() === '') {
        submitError.value = `请填写「${f.label}」`
        return
      }
    }
    // 数字字段转数值后再提交
    if (f.type === 'number' && v !== undefined && v !== null && String(v).trim() !== '') {
      const n = Number(v)
      if (Number.isNaN(n)) {
        submitError.value = `「${f.label}」需要是数字`
        return
      }
      localValues[f.key] = n
    }
    // 手机号/身份证客户端预检（服务端仍会校验）
    const sv = typeof v === 'string' ? v.trim() : ''
    if (sv) {
      if (f.type === 'phone' && !/^1[3-9]\d{9}$/.test(sv)) {
        submitError.value = `「${f.label}」需要是 11 位手机号`
        return
      }
      if (f.type === 'idcard' && !/^\d{17}[\dXx]$/.test(sv)) {
        submitError.value = `「${f.label}」需要是 18 位身份证号`
        return
      }
    }
  }

  busy.value = true
  try {
    // 编辑模式下保留原有附件：key 为 att:<id> 的引用替换为服务端已存附件
    const values: Record<string, unknown> = {}
    for (const f of form.value.fields) {
      values[f.key] = localValues[f.key]
    }
    const res = editMode.value
      ? (isScanMode.value
          ? await updateScanMine(scanCode.value, code.value, values)
          : await updateMyResponse(token.value, code.value, values))
      : (isScanMode.value
          ? await submitScanForm(scanCode.value, values)
          : await submitPublicForm(token.value, values))
    if (res.data?.code === 0) {
      if (editMode.value) {
        editCode.value = code.value
        recordStatus.value = form.value.require_review ? 'pending' : 'valid'
        reviewNote.value = ''
      } else {
        editCode.value = res.data.data.edit_code || ''
        recordStatus.value = form.value.require_review ? 'pending' : 'valid'
      }
      submitted.value = true
      window.scrollTo({ top: 0 })
    } else {
      submitError.value = res.data?.message || '提交失败，请重试'
    }
  } catch (err: unknown) {
    const resp = (err as { response?: { data?: { message?: string } } })?.response
    submitError.value = resp?.data?.message || '提交失败，请检查网络后重试'
  } finally {
    busy.value = false
  }
}

// 后端状态归一：老数据可能有空值，按「待审」处理。
function normalizeStatus(s: unknown): RecordStatus {
  return s === 'valid' || s === 'invalid' || s === 'pending' ? s : 'pending'
}

function copyEditLink() {
  // BASE_URL 兼容飞牛网关部署（/app/techfunway-collect/）与直连部署（/）。
  const base = import.meta.env.BASE_URL || '/'
  const url = `${window.location.origin}${base}f/${token.value}?code=${editCode.value}`
  // 查看码与修改码是同一个码，区别只在这条记录能不能改。
  copyText(url)
}

onMounted(loadForm)
</script>
