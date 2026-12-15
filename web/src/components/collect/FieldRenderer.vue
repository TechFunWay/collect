<template>
  <div class="space-y-1.5">
    <label class="block text-sm font-medium text-foreground">
      {{ field.label }}
      <span v-if="field.required" class="text-red-500">*</span>
      <!-- 扫码带出的维度字段：锁定的标「扫码锁定」，未锁定的标「扫码带出」 -->
      <span v-if="locked" class="ml-1.5 text-xs font-normal text-brand-600 dark:text-brand-400">扫码锁定</span>
      <span
        v-else-if="field.dimension"
        class="ml-1.5 text-xs font-normal text-muted-foreground"
        title="这个值由二维码带出，可以修改"
      >扫码带出</span>
    </label>

    <div :class="locked ? 'pointer-events-none select-none opacity-70' : ''">
    <!-- 单行文本 -->
    <input
      v-if="field.type === 'text'"
      type="text"
      class="input-field w-full"
      :placeholder="field.placeholder || `请输入${field.label}`"
      :value="modelValue as string"
      @input="emit('update:modelValue', ($event.target as HTMLInputElement).value)"
    />

    <!-- 多行文本 -->
    <textarea
      v-else-if="field.type === 'textarea'"
      class="input-field w-full min-h-24"
      :placeholder="field.placeholder || `请输入${field.label}`"
      :value="modelValue as string"
      @input="emit('update:modelValue', ($event.target as HTMLTextAreaElement).value)"
    ></textarea>

    <!-- 数字 -->
    <input
      v-else-if="field.type === 'number'"
      type="number"
      inputmode="decimal"
      class="input-field w-full"
      :placeholder="field.placeholder || `请输入${field.label}`"
      :value="modelValue === null || modelValue === undefined ? '' : String(modelValue)"
      @input="emit('update:modelValue', ($event.target as HTMLInputElement).value)"
    />

    <!-- 手机号 -->
    <input
      v-else-if="field.type === 'phone'"
      type="tel"
      inputmode="numeric"
      maxlength="11"
      class="input-field w-full"
      :placeholder="field.placeholder || '请输入 11 位手机号'"
      :value="modelValue as string"
      @input="emit('update:modelValue', ($event.target as HTMLInputElement).value)"
    />

    <!-- 身份证号 -->
    <input
      v-else-if="field.type === 'idcard'"
      type="text"
      maxlength="18"
      autocapitalize="characters"
      class="input-field w-full"
      :placeholder="field.placeholder || '请输入 18 位身份证号'"
      :value="modelValue as string"
      @input="emit('update:modelValue', ($event.target as HTMLInputElement).value)"
    />

    <!-- 日期：保留原生日期输入，另加可点击日历按钮，兼容 PC 与手机 -->
    <div v-else-if="field.type === 'date'" class="relative">
      <input
        :ref="(el) => (dateInputs[field.key] = el as HTMLInputElement)"
        type="date"
        class="input-field date-input w-full cursor-pointer pr-11"
        :value="modelValue as string"
        @input="emit('update:modelValue', ($event.target as HTMLInputElement).value)"
      />
      <button
        type="button"
        class="absolute right-2 top-1/2 -translate-y-1/2 inline-flex h-8 w-8 items-center justify-center rounded-lg text-muted-foreground hover:bg-muted hover:text-foreground transition-colors"
        aria-label="选择日期"
        @click="openDatePicker(field.key)"
      >
        <svg class="w-5 h-5" fill="none" stroke="currentColor" viewBox="0 0 24 24">
          <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M8 7V3m8 4V3m-9 8h10M5 21h14a2 2 0 002-2V7a2 2 0 00-2-2H5a2 2 0 00-2 2v12a2 2 0 002 2z" />
        </svg>
      </button>
    </div>

    <!-- 单选下拉 -->
    <select
      v-else-if="field.type === 'select'"
      class="input-field w-full"
      :value="modelValue as string"
      @change="emit('update:modelValue', ($event.target as HTMLSelectElement).value)"
    >
      <option value="">请选择{{ field.label }}</option>
      <option v-for="opt in selectOptions" :key="opt" :value="opt">{{ opt }}</option>
    </select>

    <!-- 多选 -->
    <div v-else-if="field.type === 'multiselect'" class="flex flex-wrap gap-2 pt-1">
      <label
        v-for="opt in field.options"
        :key="opt"
        class="inline-flex items-center gap-2 px-3 py-2 rounded-xl border text-sm cursor-pointer select-none transition-colors"
        :class="isChecked(opt) ? 'border-brand-500 bg-brand-50 dark:bg-brand-500/15 text-brand-700 dark:text-brand-300' : 'border-border text-foreground hover:border-brand-300'"
      >
        <input
          type="checkbox"
          class="accent-brand-600"
          :checked="isChecked(opt)"
          @change="toggleOption(opt)"
        />
        {{ opt }}
      </label>
    </div>

    <!-- 附件 -->
    <div v-else-if="field.type === 'file'" class="space-y-2">
      <div
        v-if="(refs || []).length < maxFiles"
        class="rounded-xl border-2 border-dashed border-border p-4 text-center"
      >
        <input
          :ref="(el) => (fileInputs[field.key] = el as HTMLInputElement)"
          type="file"
          class="hidden"
          @change="onPickFiles"
        />
        <button type="button" class="btn-secondary !px-4 !py-2 text-sm" @click="fileInputs[field.key]?.click()">
          选择文件
        </button>
        <p class="text-xs text-muted-foreground mt-2">单个不超过 20MB，最多 {{ maxFiles }} 个</p>
      </div>
      <ul v-if="(refs || []).length" class="space-y-1.5">
        <li
          v-for="(ref, i) in refs"
          :key="ref.key"
          class="flex items-center justify-between gap-2 rounded-xl bg-muted px-3 py-2 text-sm"
        >
          <span class="truncate text-foreground">{{ ref.name }}</span>
          <span class="shrink-0 text-xs text-muted-foreground">{{ formatSize(ref.size) }}</span>
          <button type="button" class="shrink-0 text-red-500 hover:text-red-600" @click="removeRef(i)">移除</button>
        </li>
      </ul>
      <p v-if="uploadError" class="text-xs text-red-500">{{ uploadError }}</p>
    </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import {
  uploadPublicAttachment,
  type CollectField,
  type FileRef,
} from '../../api/collect'

const props = defineProps<{
  field: CollectField
  modelValue: unknown
  token: string
  editCode: string
  /** 扫码进入时维度字段被锁定：显示值但不可编辑，并给一行说明 */
  locked?: boolean
}>()

const emit = defineEmits<{
  'update:modelValue': [value: unknown]
}>()

const fileInputs = ref<Record<string, HTMLInputElement | null>>({})
const dateInputs = ref<Record<string, HTMLInputElement | null>>({})
const uploading = ref(false)
const uploadError = ref('')

const refs = computed<FileRef[] | null>(() => {
  if (props.field.type !== 'file') return null
  return (props.modelValue as FileRef[] | undefined) || []
})

const maxFiles = computed(() => Math.min(Math.max(props.field.max_files || 1, 1), 3))

// selectOptions 单选下拉的选项。
//
// 扫码维度值可能不在字段选项里（历史数据、或选项后来被改过），此时若只渲染
// field.options，下拉会显示空白、看起来像「没选中也不能选」。这里把当前值补进
// 选项列表，保证扫哪个码就显示哪个值。
const selectOptions = computed<string[]>(() => {
  const opts = [...(props.field.options || [])]
  const cur = typeof props.modelValue === 'string' ? props.modelValue.trim() : ''
  if (cur && !opts.includes(cur)) {
    return [cur, ...opts]
  }
  return opts
})

function openDatePicker(key: string) {
  const input = dateInputs.value[key]
  if (!input) return
  const picker = input as HTMLInputElement & { showPicker?: () => void }
  if (typeof picker.showPicker === 'function') {
    try {
      picker.showPicker()
      return
    } catch {
      // 部分浏览器不允许 showPicker，退回原生点击。
    }
  }
  input.click()
}

function isChecked(opt: string) {
  return Array.isArray(props.modelValue) && (props.modelValue as string[]).includes(opt)
}

function toggleOption(opt: string) {
  const current = Array.isArray(props.modelValue) ? [...(props.modelValue as string[])] : []
  const idx = current.indexOf(opt)
  if (idx >= 0) current.splice(idx, 1)
  else current.push(opt)
  emit('update:modelValue', current)
}

async function onPickFiles(e: Event) {
  const input = e.target as HTMLInputElement
  const files = Array.from(input.files || [])
  input.value = ''
  if (!files.length) return
  uploadError.value = ''
  uploading.value = true
  try {
    const next = [...(refs.value || [])]
    for (const file of files) {
      if (next.length >= maxFiles.value) {
        uploadError.value = `「${props.field.label}」最多 ${maxFiles.value} 个文件`
        break
      }
      if (file.size > 20 * 1024 * 1024) {
        uploadError.value = `「${file.name}」超过 20MB`
        continue
      }
      const res = await uploadPublicAttachment(props.token, file, props.editCode)
      if (res.data?.code === 0) {
        next.push({ key: res.data.data.key, name: res.data.data.name, size: res.data.data.size })
      } else {
        uploadError.value = res.data?.message || '上传失败，请重试'
      }
    }
    emit('update:modelValue', next)
  } finally {
    uploading.value = false
  }
}

function removeRef(i: number) {
  const next = [...(refs.value || [])]
  next.splice(i, 1)
  emit('update:modelValue', next)
}

function formatSize(size: number) {
  if (size < 1024) return `${size} B`
  if (size < 1024 * 1024) return `${(size / 1024).toFixed(1)} KB`
  return `${(size / 1024 / 1024).toFixed(1)} MB`
}

defineExpose({ uploading })
</script>

<style scoped>
.date-input::-webkit-calendar-picker-indicator {
  display: none;
}

.date-input::-ms-calendar-picker-indicator {
  display: none;
}
</style>
