<template>
  <div class="page-container animate-fade-in">
    <PageHeader title="自动导出" description="每天定时把搜集记录导出为 Excel 并通过邮件备份，防止设备故障导致数据丢失。" />

    <div v-if="message" class="rounded-xl px-4 py-3 text-sm" :class="messageType === 'error' ? 'bg-red-50 dark:bg-red-500/10 border border-red-200 dark:border-red-500/30 text-red-700 dark:text-red-300' : 'bg-emerald-50 dark:bg-emerald-500/10 border border-emerald-200 dark:border-emerald-500/30 text-emerald-700 dark:text-emerald-300'">
      {{ message }}
    </div>

    <div v-if="loading" class="surface rounded-2xl p-6 text-sm text-muted-foreground">正在加载导出设置…</div>

    <template v-else>
      <div class="grid grid-cols-1 xl:grid-cols-2 gap-4">
        <section class="surface rounded-2xl p-4 sm:p-6 space-y-3 sm:space-y-5">
          <div>
            <h2 class="text-lg font-bold text-foreground">定时导出</h2>
            <p class="text-sm text-muted-foreground mt-1">按设定日期与时间自动生成 Excel 备份文件</p>
          </div>

          <label class="flex items-center justify-between gap-3 rounded-xl border border-border p-3 sm:gap-4 sm:p-4">
            <span>
              <span class="block text-sm font-semibold text-foreground">启用每日自动导出</span>
              <span class="block text-xs text-muted-foreground mt-1">关闭后不会执行定时任务，仍可手动导出</span>
            </span>
            <input v-model="form.enabled" type="checkbox" class="h-5 w-5 accent-brand-500" />
          </label>

          <div class="grid grid-cols-1 sm:grid-cols-2 gap-3 sm:gap-4">
            <div>
              <label class="block text-sm font-medium text-foreground mb-1.5">导出时间</label>
              <div class="relative">
                <input ref="timeInput" v-model="form.time" type="time" class="input-field w-full pr-11" @click="openTimePicker" />
                <button
                  type="button"
                  class="icon-btn absolute right-1 top-1/2 -translate-y-1/2 text-muted-foreground hover:text-brand-600 dark:hover:text-brand-400"
                  aria-label="选择导出时间"
                  title="选择导出时间"
                  @click="openTimePicker"
                >
                  <svg class="w-4 h-4" fill="none" stroke="currentColor" viewBox="0 0 24 24"><path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M12 8v4l3 2m6-2a9 9 0 11-18 0 9 9 0 0118 0z"/></svg>
                </button>
              </div>
            </div>
            <div>
              <label class="block text-sm font-medium text-foreground mb-1.5">导出范围</label>
              <select v-model="form.scope" class="input-field w-full">
                <option value="month">本月数据</option>
                <option value="all">全部数据</option>
              </select>
            </div>
          </div>

          <div>
            <div class="flex items-center justify-between gap-3 mb-2">
              <label class="block text-sm font-medium text-foreground">每月导出日期</label>
              <span class="text-[11px] text-muted-foreground">已选 {{ form.days.length }} 天</span>
            </div>
            <div class="flex flex-wrap gap-2 mb-3">
              <button type="button" class="btn-secondary !min-h-8 !px-3 text-xs" :class="allDaysSelected ? '!border-brand-500 !text-brand-600 dark:!text-brand-400' : ''" @click="setDays(ALL_DAYS)">每天</button>
              <button type="button" class="btn-secondary !min-h-8 !px-3 text-xs" :class="onlyDays(1) ? '!border-brand-500 !text-brand-600 dark:!text-brand-400' : ''" @click="setDays([1])">每月 1 日</button>
              <button type="button" class="btn-secondary !min-h-8 !px-3 text-xs" :class="onlyDays(15) ? '!border-brand-500 !text-brand-600 dark:!text-brand-400' : ''" @click="setDays([15])">每月 15 日</button>
              <button type="button" class="btn-secondary !min-h-8 !px-3 text-xs" :class="onlyDays(0) ? '!border-brand-500 !text-brand-600 dark:!text-brand-400' : ''" @click="setDays([0])">月末</button>
            </div>
            <div class="grid grid-cols-7 sm:grid-cols-8 gap-1.5">
              <button
                v-for="day in 31"
                :key="day"
                type="button"
                class="h-8 rounded-lg border text-xs font-medium transition-colors"
                :class="form.days.includes(day) ? 'border-brand-500 bg-brand-500 text-white' : 'border-border text-muted-foreground hover:border-brand-400 hover:text-foreground'"
                @click="toggleDay(day)"
              >{{ day }}</button>
              <button
                type="button"
                class="h-8 rounded-lg border text-[11px] font-medium transition-colors"
                :class="form.days.includes(0) ? 'border-brand-500 bg-brand-500 text-white' : 'border-border text-muted-foreground hover:border-brand-400 hover:text-foreground'"
                @click="toggleDay(0)"
              >月末</button>
            </div>
            <p class="text-[11px] text-muted-foreground mt-2">可选择多个日期；“月末”按每个月最后一天执行。</p>
          </div>

          <div>
            <label class="block text-sm font-medium text-foreground mb-1.5">本地文件保留天数</label>
            <input v-model.number="form.keep_days" type="number" min="0" max="365" class="input-field w-full" />
            <p class="text-xs text-muted-foreground mt-1">超过天数的自动导出文件会自动清理，0 表示永久保留</p>
          </div>
        </section>

        <section class="surface rounded-2xl p-4 sm:p-6 space-y-3 sm:space-y-5">
          <div>
            <h2 class="text-lg font-bold text-foreground">邮件备份</h2>
            <p class="text-sm text-muted-foreground mt-1">把 Excel 文件作为附件发送到邮箱</p>
          </div>

          <label class="flex items-center justify-between gap-3 rounded-xl border border-border p-3 sm:gap-4 sm:p-4">
            <span>
              <span class="block text-sm font-semibold text-foreground">启用邮件发送</span>
              <span class="block text-xs text-muted-foreground mt-1">需要先填写发件邮箱和授权码</span>
            </span>
            <input v-model="form.email_enabled" type="checkbox" class="h-5 w-5 accent-brand-500" />
          </label>

          <div class="grid grid-cols-1 sm:grid-cols-2 gap-3 sm:gap-4">
            <div>
              <label class="block text-sm font-medium text-foreground mb-1.5">邮箱服务商</label>
              <select v-model="form.mail.provider" class="input-field w-full">
                <option value="qq">QQ 邮箱</option>
                <option value="163">163 邮箱</option>
                <option value="gmail">Gmail</option>
                <option value="custom">其他 SMTP</option>
              </select>
            </div>
            <div>
              <label class="block text-sm font-medium text-foreground mb-1.5">发件人名称</label>
              <input v-model.trim="form.mail.from_name" class="input-field w-full" maxlength="40" placeholder="例如：搜集通" />
            </div>
          </div>

          <div class="grid grid-cols-1 sm:grid-cols-2 gap-3 sm:gap-4">
            <div>
              <label class="block text-sm font-medium text-foreground mb-1.5">发件邮箱</label>
              <input v-model.trim="form.mail.from_address" type="email" class="input-field w-full" placeholder="name@qq.com" />
            </div>
            <div>
              <label class="block text-sm font-medium text-foreground mb-1.5">接收邮箱</label>
              <input v-model.trim="form.mail.to_address" type="email" class="input-field w-full" placeholder="backup@example.com" />
            </div>
          </div>

          <div>
            <div class="flex items-center justify-between gap-3 mb-1.5">
              <label class="block text-sm font-medium text-foreground">邮箱授权码</label>
              <button type="button" class="text-[11px] font-medium text-brand-600 dark:text-brand-400 hover:underline" @click="showAuthGuide = true">获取指引</button>
            </div>
            <input v-model.trim="form.mail_password" type="password" class="input-field w-full" autocomplete="new-password" :placeholder="configured ? '已配置，留空则不修改' : '请输入邮箱授权码（不是登录密码）'" />
            <p class="text-xs text-muted-foreground mt-1">{{ providerTip }}</p>
            <button type="button" class="btn-secondary !min-h-9 text-xs mt-3" :disabled="testingMail" @click="testMail">
              {{ testingMail ? '正在发送测试邮件…' : '发送测试邮件' }}
            </button>
            <p class="text-[11px] text-muted-foreground mt-1">测试邮件使用已保存的邮箱配置</p>
          </div>

          <div v-if="form.mail.provider === 'custom'" class="grid grid-cols-1 sm:grid-cols-2 gap-3 sm:gap-4">
            <div>
              <label class="block text-sm font-medium text-foreground mb-1.5">SMTP 服务器</label>
              <input v-model.trim="form.mail.host" class="input-field w-full" placeholder="smtp.example.com" />
            </div>
            <div>
              <label class="block text-sm font-medium text-foreground mb-1.5">SMTP 端口</label>
              <input v-model.trim="form.mail.port" class="input-field w-full" inputmode="numeric" placeholder="465 或 587" />
            </div>
          </div>
        </section>
      </div>

      <div class="flex justify-end">
        <button class="btn-brand" :disabled="saving" @click="save">{{ saving ? '保存中…' : '保存设置' }}</button>
      </div>

      <section class="surface rounded-2xl p-4 sm:p-6">
        <div class="flex flex-wrap items-center justify-between gap-4">
          <div>
            <h2 class="text-lg font-bold text-foreground">立即执行</h2>
            <p class="text-sm text-muted-foreground mt-1">马上生成一次 Excel 文件，并按当前邮件设置发送</p>
          </div>
          <button class="btn-secondary" :disabled="running || !!runningTask" @click="runNow">
            {{ running || runningTask ? '正在处理…' : '立即导出并发送' }}
          </button>
        </div>

        <div v-if="runningTask" class="mt-4 rounded-xl border border-brand-500/30 bg-brand-500/10 px-4 py-3">
          <div class="flex items-center gap-2 text-sm font-semibold text-foreground">
            <span class="w-4 h-4 rounded-full border-2 border-brand-500 border-t-transparent animate-spin"></span>
            {{ taskProgressText(runningTask) }}
          </div>
          <div class="mt-3 h-1.5 rounded-full bg-muted overflow-hidden">
            <div class="h-full w-1/3 rounded-full bg-brand-gradient animate-pulse"></div>
          </div>
          <p class="text-[11px] text-muted-foreground mt-2">任务 #{{ runningTask.id }} · {{ formatTime(runningTask.created_at) }}</p>
        </div>
        <div v-else class="mt-4 rounded-xl bg-muted/60 px-4 py-3 text-sm">
          <p class="text-muted-foreground">最近执行：{{ lastExportText }}</p>
          <p v-if="form.last_export_error" class="text-red-500 mt-1 break-all">{{ form.last_export_error }}</p>
        </div>
      </section>

      <section class="surface rounded-2xl p-4 sm:p-6">
        <div class="flex flex-wrap items-center justify-between gap-3 mb-4">
          <div>
            <h2 class="text-lg font-bold text-foreground">发送记录</h2>
            <p class="text-sm text-muted-foreground mt-1">自动与手动备份任务的执行结果</p>
          </div>
          <div class="flex items-center gap-2">
            <span v-if="hasRunning" class="text-[11px] text-brand-600 dark:text-brand-400">自动刷新中…</span>
            <button class="btn-secondary !min-h-9 text-xs" :disabled="historyLoading" @click="loadHistory">刷新</button>
          </div>
        </div>

        <div v-if="historyLoading && !history.length" class="py-10 text-center text-sm text-muted-foreground">正在加载发送记录…</div>
        <div v-else-if="!history.length" class="py-10 text-center text-sm text-muted-foreground">暂无发送记录</div>
        <template v-else>
          <div class="hidden md:block overflow-x-auto">
            <table class="w-full text-sm">
              <thead>
                <tr class="text-left text-xs text-muted-foreground border-b border-border">
                  <th class="px-3 py-2 font-medium">时间</th>
                  <th class="px-3 py-2 font-medium">类型</th>
                  <th class="px-3 py-2 font-medium">文件 / 记录</th>
                  <th class="px-3 py-2 font-medium">状态</th>
                  <th class="px-3 py-2 font-medium">邮件</th>
                  <th class="px-3 py-2 font-medium">错误</th>
                </tr>
              </thead>
              <tbody class="divide-y divide-border">
                <tr v-for="task in history" :key="task.id">
                  <td class="px-3 py-2 text-muted-foreground whitespace-nowrap">{{ formatTime(task.created_at) }}</td>
                  <td class="px-3 py-2">{{ kindLabel(task.kind) }}</td>
                  <td class="px-3 py-2 max-w-64">
                    <p class="truncate text-foreground" :title="task.file_name">{{ task.file_name || '—' }}</p>
                    <p v-if="task.record_count" class="text-[11px] text-muted-foreground">{{ task.record_count }} 条记录</p>
                  </td>
                  <td class="px-3 py-2"><span class="badge" :class="taskStatusClass(task.status)">{{ taskStatusLabel(task.status) }}</span></td>
                  <td class="px-3 py-2"><span class="badge" :class="emailStatusClass(task.email_status)">{{ emailStatusLabel(task.email_status) }}</span></td>
                  <td class="px-3 py-2 max-w-72 truncate text-red-500" :title="task.error">{{ task.error || '—' }}</td>
                </tr>
              </tbody>
            </table>
          </div>

          <div class="md:hidden space-y-2">
            <div v-for="task in history" :key="task.id" class="rounded-xl border border-border bg-surface/80 px-3 py-2.5 space-y-1.5">
              <div class="flex items-center gap-2">
                <span class="text-xs text-muted-foreground">{{ formatTime(task.created_at) }}</span>
                <span class="flex-1"></span>
                <span class="badge" :class="taskStatusClass(task.status)">{{ taskStatusLabel(task.status) }}</span>
                <span class="badge" :class="emailStatusClass(task.email_status)">{{ emailStatusLabel(task.email_status) }}</span>
              </div>
              <p class="text-sm text-foreground break-all">{{ task.file_name || kindLabel(task.kind) }}</p>
              <p v-if="task.record_count" class="text-[11px] text-muted-foreground">{{ task.record_count }} 条记录</p>
              <p v-if="task.error" class="text-[11px] text-red-500 break-all">{{ task.error }}</p>
            </div>
          </div>

          <div v-if="historyTotal > historyPageSize" class="flex items-center justify-between mt-4 text-sm text-muted-foreground">
            <span>共 {{ historyTotal }} 条</span>
            <div class="flex items-center gap-2">
              <button class="btn-secondary !px-3 !py-1" :disabled="historyPage <= 1" @click="changeHistoryPage(historyPage - 1)">上一页</button>
              <span>第 {{ historyPage }} 页</span>
              <button class="btn-secondary !px-3 !py-1" :disabled="historyPage * historyPageSize >= historyTotal" @click="changeHistoryPage(historyPage + 1)">下一页</button>
            </div>
          </div>
        </template>
      </section>
    </template>

    <Modal v-model="showAuthGuide" title="邮箱授权码获取指引">
      <div class="space-y-4">
        <div>
          <p class="text-sm font-semibold text-foreground">{{ providerGuide.name }}</p>
          <p class="text-sm text-muted-foreground mt-1">{{ providerGuide.intro }}</p>
        </div>
        <ol class="space-y-2">
          <li v-for="(step, index) in providerGuide.steps" :key="index" class="flex items-start gap-2.5 text-sm text-foreground">
            <span class="mt-0.5 flex h-5 w-5 shrink-0 items-center justify-center rounded-full bg-brand-50 dark:bg-brand-500/15 text-[11px] font-bold text-brand-600 dark:text-brand-400">{{ index + 1 }}</span>
            <span class="leading-relaxed">{{ step }}</span>
          </li>
        </ol>
        <a v-if="providerGuide.url" :href="providerGuide.url" target="_blank" rel="noopener noreferrer" class="btn-secondary inline-flex">
          打开{{ providerGuide.shortName }}设置页
        </a>
        <p class="rounded-xl bg-amber-50 dark:bg-amber-500/10 border border-amber-200 dark:border-amber-500/30 px-3 py-2 text-xs text-amber-800 dark:text-amber-300">
          授权码不是邮箱登录密码。请勿填写 QQ、163 或 Gmail 的日常登录密码；授权码只保存在服务端，不会回显。
        </p>
      </div>
    </Modal>
  </div>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, reactive, ref } from 'vue'
import PageHeader from '../components/PageHeader.vue'
import Modal from '../components/Modal.vue'
import { formatDateTime } from '../utils/datetime'
import {
  getAutoExportSettings,
  saveAutoExportSettings,
  runAutoExport,
  testAutoExportMail,
  getExportHistory,
  type AutoExportSettings,
  type ExportTask,
} from '../api/collect'

const loading = ref(true)
const saving = ref(false)
const running = ref(false)
const testingMail = ref(false)
const showAuthGuide = ref(false)
const configured = ref(false)
const message = ref('')
const messageType = ref<'success' | 'error'>('success')
const history = ref<ExportTask[]>([])
const historyTotal = ref(0)
const historyPage = ref(1)
const historyPageSize = 10
const historyLoading = ref(false)
const timeInput = ref<HTMLInputElement | null>(null)
let pollTimer: number | undefined

const ALL_DAYS = Array.from({ length: 31 }, (_, index) => index + 1)

const form = reactive({
  enabled: false,
  time: '20:00',
  days: [...ALL_DAYS],
  scope: 'month' as 'month' | 'all',
  keep_days: 30,
  email_enabled: false,
  mail_password: '',
  mail: {
    provider: 'qq' as 'qq' | '163' | 'gmail' | 'custom',
    from_address: '',
    from_name: '搜集通',
    to_address: '',
    host: '',
    port: '465',
  },
  last_export_at: '',
  last_export_status: '',
  last_export_error: '',
})

const providerGuide = computed(() => ({
  qq: {
    name: 'QQ 邮箱授权码',
    shortName: 'QQ 邮箱',
    intro: 'QQ 邮箱需要先在网页版开启 SMTP 服务，才能生成授权码。',
    steps: [
      '使用电脑浏览器登录 QQ 邮箱网页版。',
      '进入「设置 → 账号」，找到「POP3/IMAP/SMTP/Exchange/CardDA」服务。',
      '开启「POP3/SMTP 服务」，按页面提示完成验证。',
      '保存后页面会显示 16 位授权码，复制并粘贴到上方输入框。',
    ],
    url: 'https://mail.qq.com/',
  },
  '163': {
    name: '163 邮箱授权码',
    shortName: '163 邮箱',
    intro: '163 邮箱需要开启 POP3/SMTP 服务，并设置客户端授权密码。',
    steps: [
      '使用电脑浏览器登录 163 邮箱网页版。',
      '进入「设置 → POP3/SMTP/IMAP」，开启 POP3/SMTP/IMAP 服务。',
      '找到「客户端授权密码」，点击「开启」并按提示完成手机验证。',
      '设置授权密码后，将生成的授权码复制到上方输入框。',
    ],
    url: 'https://mail.163.com/',
  },
  gmail: {
    name: 'Gmail 应用专用密码',
    shortName: 'Google 账号',
    intro: 'Gmail 建议使用应用专用密码，并需要先开启两步验证。',
    steps: [
      '打开 Google 账号安全页面，确认已开启两步验证。',
      '在「安全性 → 登录 Google」中找到「应用专用密码」。',
      '选择应用「邮件」、设备「其他」，点击「生成」。',
      '复制生成的 16 位应用专用密码，粘贴到上方输入框。',
    ],
    url: 'https://myaccount.google.com/security',
  },
  custom: {
    name: '自定义 SMTP 授权码',
    shortName: '邮箱服务商',
    intro: '不同邮箱服务商的名称可能不同，通常叫做授权码、应用密码或客户端密码。',
    steps: [
      '登录邮箱服务商网页版，进入安全或 SMTP 服务设置。',
      '开启 POP3/SMTP/IMAP 或 SMTP 发信服务。',
      '在安全设置中创建「应用密码」「授权码」或「客户端密码」。',
      '复制生成的密码，并确认 SMTP 服务器与端口填写正确。',
    ],
    url: '',
  },
}[form.mail.provider] || {
  name: '邮箱授权码',
  shortName: '邮箱服务商',
  intro: '请登录邮箱服务商开启 SMTP 服务并获取授权码。',
  steps: ['开启 SMTP 服务。', '创建应用密码或授权码。', '复制授权码到上方输入框。'],
  url: '',
}))

const providerTip = computed(() => ({
  qq: 'QQ 邮箱：请在“设置 → 账号”开启 SMTP 服务并生成授权码；系统自动使用 smtp.qq.com:465。',
  '163': '163 邮箱：请在“设置 → POP3/SMTP/IMAP”开启服务并生成客户端授权密码；系统自动使用 smtp.163.com:465。',
  gmail: 'Gmail：请使用应用专用密码；系统自动使用 smtp.gmail.com:465。',
  custom: '请填写邮箱服务商提供的 SMTP 服务器、端口和授权码。',
}[form.mail.provider] || ''))

const allDaysSelected = computed(() => ALL_DAYS.every((day) => form.days.includes(day)))

const runningTask = computed(() => history.value.find((task) => task.status === 'running' || task.email_status === 'sending') || null)
const hasRunning = computed(() => history.value.some((task) => task.status === 'running' || task.email_status === 'sending'))

const lastExportText = computed(() => {
  const latest = history.value[0]
  if (latest) return `${formatTime(latest.created_at)} · ${taskStatusLabel(latest.status)}`
  if (!form.last_export_at) return '尚未执行'
  const time = formatDateTime(form.last_export_at)
  if (form.last_export_status === 'success') return `${time} · 成功`
  if (form.last_export_status === 'failed') return `${time} · 失败`
  return time
})

function show(text: string, type: 'success' | 'error' = 'success') {
  message.value = text
  messageType.value = type
}

function apiErrorMessage(err: unknown, fallback: string) {
  const value = err as { response?: { data?: { message?: string } } }
  return value?.response?.data?.message || fallback
}

function formatTime(value: string) {
  return formatDateTime(value)
}

function kindLabel(kind: ExportTask['kind']) {
  if (kind === 'scheduled') return '定时备份'
  if (kind === 'test') return '邮件测试'
  return '手动备份'
}

function taskStatusLabel(status: ExportTask['status']) {
  if (status === 'running') return '处理中'
  if (status === 'failed') return '失败'
  return '完成'
}

function taskStatusClass(status: ExportTask['status']) {
  if (status === 'running') return 'bg-brand-50 dark:bg-brand-500/15 text-brand-700 dark:text-brand-300'
  if (status === 'failed') return 'bg-red-50 dark:bg-red-500/10 text-red-600 dark:text-red-400'
  return 'bg-emerald-50 dark:bg-emerald-500/10 text-emerald-700 dark:text-emerald-400'
}

function emailStatusLabel(status: ExportTask['email_status']) {
  if (status === 'sending') return '发送中'
  if (status === 'sent') return '已发送'
  if (status === 'failed') return '发送失败'
  return '未发送'
}

function emailStatusClass(status: ExportTask['email_status']) {
  if (status === 'sending') return 'bg-amber-50 dark:bg-amber-500/10 text-amber-700 dark:text-amber-400'
  if (status === 'sent') return 'bg-emerald-50 dark:bg-emerald-500/10 text-emerald-700 dark:text-emerald-400'
  if (status === 'failed') return 'bg-red-50 dark:bg-red-500/10 text-red-600 dark:text-red-400'
  return 'bg-muted text-muted-foreground'
}

function taskProgressText(task: ExportTask) {
  if (task.email_status === 'sending') return 'Excel 已生成，正在发送邮件…'
  return '正在生成 Excel 备份文件…'
}

function onlyDays(day: number) {
  return form.days.length === 1 && form.days[0] === day
}

function setDays(days: number[]) {
  form.days = [...new Set(days)].sort((a, b) => a - b)
}

function toggleDay(day: number) {
  if (form.days.includes(day)) form.days = form.days.filter((item) => item !== day)
  else setDays([...form.days, day])
}

function openTimePicker() {
  const input = timeInput.value
  if (!input) return
  try {
    if (typeof input.showPicker === 'function') {
      input.showPicker()
      return
    }
  } catch {
    // 浏览器不允许直接唤起时退回聚焦，仍可点击原生控件选择。
  }
  input.focus()
}

function applySettings(data: AutoExportSettings) {
  form.enabled = !!data.enabled
  form.time = data.time || '20:00'
  form.days = Array.isArray(data.days) && data.days.length ? [...new Set(data.days)].sort((a, b) => a - b) : [...ALL_DAYS]
  form.scope = data.scope || 'month'
  form.keep_days = Number(data.keep_days ?? 30)
  form.email_enabled = !!data.email_enabled
  form.mail.provider = data.mail?.provider || 'qq'
  form.mail.from_address = data.mail?.from_address || ''
  form.mail.from_name = data.mail?.from_name || '搜集通'
  form.mail.to_address = data.mail?.to_address || ''
  form.mail.host = data.mail?.host || ''
  form.mail.port = String(data.mail?.port || '465')
  form.last_export_at = data.last_export_at || ''
  form.last_export_status = data.last_export_status || ''
  form.last_export_error = data.last_export_error || ''
  configured.value = !!data.mail?.configured
}

async function load() {
  loading.value = true
  try {
    const res = await getAutoExportSettings()
    if (res.data?.code === 0) applySettings(res.data.data)
    else show(res.data?.message || '加载导出设置失败', 'error')
  } catch {
    show('加载导出设置失败，请重试', 'error')
  } finally {
    loading.value = false
  }
}

async function loadHistory() {
  historyLoading.value = true
  try {
    const res = await getExportHistory({ page: historyPage.value, pageSize: historyPageSize })
    if (res.data?.code === 0) {
      history.value = res.data.data.items || []
      historyTotal.value = res.data.data.total || 0
    }
  } catch {
    // 历史加载失败不打断设置页使用。
  } finally {
    historyLoading.value = false
  }
}

function schedulePoll() {
  window.clearTimeout(pollTimer)
  pollTimer = window.setTimeout(async () => {
    await loadHistory()
    if (hasRunning.value || running.value) schedulePoll()
    else running.value = false
  }, 1500)
}

function changeHistoryPage(page: number) {
  historyPage.value = page
  loadHistory()
}

async function save() {
  saving.value = true
  message.value = ''
  if (!form.days.length) {
    show('请至少选择一个导出日期', 'error')
    saving.value = false
    return
  }
  try {
    const res = await saveAutoExportSettings({
      enabled: form.enabled,
      time: form.time,
      days: form.days,
      scope: form.scope,
      keep_days: form.keep_days,
      email_enabled: form.email_enabled,
      mail: { ...form.mail, port: Number(form.mail.port) },
      ...(form.mail_password ? { mail_password: form.mail_password } : {}),
    })
    if (res.data?.code === 0) {
      if (form.mail_password) configured.value = true
      form.mail_password = ''
      show('导出设置已保存')
      await load()
    } else {
      show(res.data?.message || '保存失败', 'error')
    }
  } catch {
    show('保存失败，请重试', 'error')
  } finally {
    saving.value = false
  }
}

async function testMail() {
  testingMail.value = true
  message.value = ''
  try {
    const res = await testAutoExportMail()
    if (res.data?.code === 0) {
      show('测试邮件已发送，请检查接收邮箱')
      await loadHistory()
    } else {
      show(res.data?.message || '测试邮件发送失败', 'error')
    }
  } catch (err) {
    show(apiErrorMessage(err, '测试邮件发送失败，请重试'), 'error')
  } finally {
    testingMail.value = false
  }
}

async function runNow() {
  running.value = true
  message.value = ''
  try {
    const res = await runAutoExport()
    if (res.data?.code === 0) {
      show('备份任务已创建，正在后台处理')
      historyPage.value = 1
      await loadHistory()
      schedulePoll()
    } else {
      running.value = false
      show(res.data?.message || '导出失败', 'error')
    }
  } catch (err) {
    running.value = false
    show(apiErrorMessage(err, '导出失败，请重试'), 'error')
  }
}

onMounted(async () => {
  await load()
  await loadHistory()
  if (hasRunning.value) schedulePoll()
})

onBeforeUnmount(() => {
  window.clearTimeout(pollTimer)
})
</script>
