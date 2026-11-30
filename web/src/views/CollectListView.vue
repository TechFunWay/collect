<template>
  <div class="page-container animate-fade-in">
    <PageHeader title="搜集表单" description="创建和编辑搜集表单，设置字段、分享链接与填写规则。">
      <template #actions>
        <button class="btn-brand" @click="router.push('/admin/collect/edit/new')">新建搜集</button>
      </template>
    </PageHeader>

    <div v-if="notice" class="mb-3 rounded-xl bg-brand-50 dark:bg-brand-500/10 border border-brand-100 dark:border-brand-500/20 px-3 py-2 text-xs text-foreground sm:text-sm">
      {{ notice }}
    </div>

    <div v-if="loading" class="grid grid-cols-1 md:grid-cols-2 xl:grid-cols-3 gap-3 md:gap-4" aria-hidden="true">
      <div v-for="n in 3" :key="n" class="surface rounded-2xl p-5 space-y-3">
        <div class="h-5 w-2/3 animate-pulse rounded-lg bg-muted"></div>
        <div class="h-3 w-1/2 animate-pulse rounded bg-muted"></div>
        <div class="h-3 w-1/3 animate-pulse rounded bg-muted"></div>
      </div>
    </div>

    <div v-else-if="items.length === 0" class="surface rounded-2xl p-8 text-center sm:p-12">
      <div class="w-14 h-14 mx-auto rounded-2xl bg-brand-gradient flex items-center justify-center shadow-glow">
        <svg class="w-8 h-8 text-white" fill="none" stroke="currentColor" viewBox="0 0 24 24"><path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M9 5H7a2 2 0 00-2 2v12a2 2 0 002 2h10a2 2 0 002-2V7a2 2 0 00-2-2h-2M9 5a2 2 0 002 2h2a2 2 0 002-2M9 5a2 2 0 012-2h2a2 2 0 012 2m-6 9l2 2 4-4"/></svg>
      </div>
      <p class="text-lg font-bold text-foreground mt-4">还没有搜集</p>
      <p class="text-sm text-muted-foreground mt-1">比如：队员身份信息、公司资产登记、活动报名……</p>
      <button class="btn-brand mt-5" @click="router.push('/admin/collect/edit/new')">创建第一个搜集</button>
    </div>

    <div v-else class="grid grid-cols-1 md:grid-cols-2 xl:grid-cols-3 gap-3 md:gap-4">
      <div
        v-for="coll in items"
        :key="coll.id"
        class="surface rounded-2xl p-4 sm:p-5 flex flex-col gap-2.5 sm:gap-3 cursor-pointer hover:-translate-y-0.5 transition-all active:bg-muted/50"
        @click="router.push(`/admin/collect/${coll.id}/responses`)"
      >
        <div class="flex items-start justify-between gap-2">
          <h3 class="font-bold text-foreground leading-snug">{{ coll.title }}</h3>
          <span class="badge shrink-0" :class="statusClass(coll)">{{ statusLabel(coll) }}</span>
        </div>
        <p v-if="coll.description" class="text-xs text-muted-foreground line-clamp-2 sm:text-sm">{{ coll.description }}</p>
        <div class="flex-1"></div>
        <div class="space-y-1 text-xs text-muted-foreground">
          <div class="flex items-center justify-between gap-2">
            <span>已填 <b class="text-brand-600 dark:text-brand-400">{{ coll.response_count }}</b> 份</span>
            <span v-if="coll.deadline" :class="isExpired(coll) ? 'text-red-500' : ''">截止 {{ formatDate(coll.deadline) }}</span>
          </div>
          <div class="flex flex-wrap items-center gap-x-3 gap-y-0.5 text-[11px] sm:text-xs">
            <span>创建 {{ formatDateTime(coll.created_at) }}</span>
            <span v-if="isEdited(coll)">修改 {{ formatDateTime(coll.updated_at) }}</span>
          </div>
        </div>
        <div class="flex gap-2 pt-1 border-t border-border" @click.stop>
          <button class="btn-secondary flex-1 !min-h-8 text-[11px] sm:!min-h-9 sm:text-xs" @click="router.push({ name: 'Records', query: { collection_id: coll.id } })">记录</button>
          <button class="btn-secondary flex-1 !min-h-8 text-[11px] sm:!min-h-9 sm:text-xs" @click="router.push(`/admin/collect/edit/${coll.id}`)">编辑</button>
          <button class="btn-secondary flex-1 !min-h-8 text-[11px] sm:!min-h-9 sm:text-xs" :disabled="copying === coll.id" @click="duplicate(coll)">{{ copying === coll.id ? '复制中…' : '复制' }}</button>
          <button class="btn-secondary flex-1 !min-h-8 text-[11px] sm:!min-h-9 sm:text-xs" @click="router.push(`/admin/collect/${coll.id}/responses`)">统计</button>
          <button class="flex-1 min-h-8 text-[11px] text-red-500 hover:text-red-600 sm:min-h-9 sm:text-xs" @click="remove(coll)">删除</button>
        </div>
      </div>
    </div>

    <ConfirmDialog v-model="confirmVisible" title="删除搜集表单" message="确定删除这个搜集表单吗？删除后可在回收站恢复。" @confirm="confirmRemove" />
  </div>
</template>

<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import PageHeader from '../components/PageHeader.vue'
import ConfirmDialog from '../components/ConfirmDialog.vue'
import { listCollections, deleteCollection, copyCollection, type Collection } from '../api/collect'

const router = useRouter()
const items = ref<Collection[]>([])
const loading = ref(true)
const confirmVisible = ref(false)
const removing = ref<Collection | null>(null)
const copying = ref<number | null>(null)
const notice = ref('')

async function load() {
  loading.value = true
  try {
    const res = await listCollections()
    if (res.data?.code === 0) items.value = res.data.data.items || []
  } finally {
    loading.value = false
  }
}

function isExpired(coll: Collection) {
  return coll.deadline ? new Date(coll.deadline).getTime() < Date.now() : false
}

function statusLabel(coll: Collection) {
  if (coll.status === 'closed') return '已关闭'
  if (isExpired(coll)) return '已截止'
  return '收集中'
}

function statusClass(coll: Collection) {
  if (coll.status === 'closed') return 'bg-muted text-muted-foreground'
  if (isExpired(coll)) return 'bg-red-50 dark:bg-red-500/10 text-red-600 dark:text-red-400'
  return 'bg-brand-50 dark:bg-brand-500/15 text-brand-700 dark:text-brand-300'
}

function formatDate(s: string | null) {
  if (!s) return ''
  return new Date(s).toLocaleDateString('zh-CN', { month: 'numeric', day: 'numeric' })
}

// 创建/修改时间精确到分钟，同一天创建的多个表单也分得清。
function formatDateTime(s: string | null) {
  if (!s) return ''
  return new Date(s).toLocaleString('zh-CN', {
    year: 'numeric', month: '2-digit', day: '2-digit',
    hour: '2-digit', minute: '2-digit',
  })
}

// 只改过标题之类的也会刷新 updated_at；差 1 分钟内不显示「修改」，避免新建即显示。
function isEdited(coll: Collection) {
  if (!coll.updated_at) return false
  return new Date(coll.updated_at).getTime() - new Date(coll.created_at).getTime() > 60_000
}

async function duplicate(coll: Collection) {
  if (copying.value) return
  copying.value = coll.id
  notice.value = ''
  try {
    const res = await copyCollection(coll.id)
    if (res.data?.code === 0) {
      // 复制完直接进编辑页：副本通常还要改标题/字段再发出去，
      // 停在列表还得再找一次副本，多一步。
      const created = res.data.data
      notice.value = `已复制为「${created.title}」，正在打开编辑页…`
      copying.value = null
      await router.push(`/admin/collect/edit/${created.id}`)
      return
    }
    notice.value = res.data?.message || '复制失败'
  } catch {
    notice.value = '复制失败，请重试'
  } finally {
    copying.value = null
  }
}

function remove(coll: Collection) {
  removing.value = coll
  confirmVisible.value = true
}

async function confirmRemove() {
  if (!removing.value) return
  await deleteCollection(removing.value.id)
  confirmVisible.value = false
  await load()
}

onMounted(load)
</script>
