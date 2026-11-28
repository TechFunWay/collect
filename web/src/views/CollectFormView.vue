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

          <div v-if="form.allow_edit" class="mt-6 rounded-xl bg-muted p-4 text-left">
            <p class="text-sm font-medium text-foreground">想修改？记住这串修改码：</p>
            <p class="mt-2 text-center text-3xl font-display font-extrabold tracking-[0.3em] text-brand-600 dark:text-brand-400 select-all">{{ editCode }}</p>
            <p class="text-xs text-muted-foreground mt-3">把当前页面链接分享给自己（或收藏本页），打开后凭修改码即可查看并修改这次提交；也可以把修改码连同链接一起告诉组织者代为修改。</p>
            <button type="button" class="btn-brand w-full mt-3" @click="copyEditLink">复制我的填写链接</button>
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
            <p class="text-lg font-bold text-foreground">该提交已审核通过</p>
            <p class="text-sm text-muted-foreground mt-2">已审核通过的记录不能再修改，如需变更请联系组织者。</p>
          </div>

          <form v-else class="surface rounded-2xl p-5 sm:p-6 space-y-5" @submit.prevent="submit">
            <FieldRenderer
              v-for="f in form.fields"
              :key="f.key"
              :ref="(el) => (rendererRefs[f.key] = el as InstanceType<typeof FieldRenderer>)"
              :field="f"
              :token="token"
              :edit-code="code"
              v-model="localValues[f.key]"
            />

            <p v-if="submitError" class="text-sm text-red-500">{{ submitError }}</p>

            <button type="submit" class="btn-brand w-full !py-3 text-base" :disabled="busy || (form.status !== 'open' && !editMode)">
              <span v-if="busy">{{ editMode ? '保存中…' : '提交中…' }}</span>
              <span v-else-if="editMode">保存修改</span>
              <span v-else>提交</span>
            </button>
          </form>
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
import {
  getPublicForm,
  getMyResponse,
  submitPublicForm,
  updateMyResponse,
  type FileRef,
  type PublicForm,
  type RecordStatus,
} from '../api/collect'

const route = useRoute()
const token = computed(() => String(route.params.token || ''))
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

const banner = computed(() => {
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
    const res = await getPublicForm(token.value)
    if (res.data?.code === 0) {
      form.value = res.data.data
      if (code.value) {
        editMode.value = true
        await loadMine()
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

async function loadMine() {
  try {
    const res = await getMyResponse(token.value, code.value)
    if (res.data?.code === 0) {
      const data = res.data.data
      recordStatus.value = data.status || ''
      reviewNote.value = data.review_note || ''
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
      ? await updateMyResponse(token.value, code.value, values)
      : await submitPublicForm(token.value, values)
    if (res.data?.code === 0) {
      if (editMode.value) {
        editCode.value = code.value
        recordStatus.value = 'pending'
        reviewNote.value = ''
      } else {
        editCode.value = res.data.data.edit_code || ''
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

function copyEditLink() {
  // BASE_URL 兼容飞牛网关部署（/app/techfunway-collect/）与直连部署（/）。
  const base = import.meta.env.BASE_URL || '/'
  const url = `${window.location.origin}${base}f/${token.value}?code=${editCode.value}`
  navigator.clipboard?.writeText(url).catch(() => {})
}

onMounted(loadForm)
</script>
