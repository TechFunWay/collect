<template>
  <div class="page-container animate-fade-in">
    <!-- Hero -->
    <div class="relative overflow-hidden rounded-2xl bg-brand-gradient p-4 sm:p-8 shadow-glow">
      <div class="hidden sm:block absolute -top-16 -right-16 w-64 h-64 rounded-full bg-white/10 blur-2xl"></div>
      <div class="hidden sm:block absolute -bottom-20 -left-10 w-56 h-56 rounded-full bg-black/10 blur-2xl"></div>
      <div class="relative">
        <p class="text-white/80 text-xs font-medium sm:text-sm">{{ greeting }}，欢迎回来 👋</p>
        <h1 class="text-xl sm:text-3xl font-extrabold text-white mt-1 sm:mt-2">{{ authStore.user?.username || '用户' }}</h1>
        <p class="text-white/80 mt-2 max-w-2xl text-xs sm:mt-3 sm:text-base">{{ authStore.siteTitle }} —— 设计表单、收集信息、审核记录，一站式完成。</p>
        <div class="flex flex-wrap gap-2 mt-3 sm:gap-3 sm:mt-6">
          <RouterLink to="/admin/collect" class="inline-flex items-center gap-1.5 px-3 py-2 rounded-xl bg-white text-brand-700 text-xs font-semibold hover:bg-white/90 active:scale-[0.98] transition-colors sm:gap-2 sm:px-4 sm:py-2.5 sm:text-sm">搜集表单</RouterLink>
          <RouterLink to="/admin/records" class="inline-flex items-center gap-1.5 px-3 py-2 rounded-xl bg-white/15 text-white text-xs font-semibold hover:bg-white/25 active:scale-[0.98] transition-colors sm:gap-2 sm:px-4 sm:py-2.5 sm:text-sm">搜集记录</RouterLink>
          <RouterLink to="/admin/collect/edit/new" class="inline-flex items-center gap-1.5 px-3 py-2 rounded-xl bg-white/15 text-white text-xs font-semibold hover:bg-white/25 active:scale-[0.98] transition-colors sm:gap-2 sm:px-4 sm:py-2.5 sm:text-sm">新建搜集</RouterLink>
        </div>
      </div>
    </div>

    <!-- 使用流程置顶 -->
    <section class="surface rounded-2xl p-5 sm:p-6">
      <div class="flex items-center justify-between gap-3 mb-3 sm:mb-5">
        <div>
          <h2 class="text-base font-bold text-foreground sm:text-lg">使用流程</h2>
          <p class="text-xs text-muted-foreground mt-0.5 sm:text-sm sm:mt-1">从设计表单到审核归档，四步完成</p>
        </div>
      </div>
      <div class="grid grid-cols-1 sm:grid-cols-2 xl:grid-cols-4 gap-x-6 gap-y-2 sm:gap-y-3">
        <div v-for="(step, i) in steps" :key="step" class="flex items-center gap-2 text-xs text-foreground/80 sm:gap-3 sm:text-sm">
          <span class="w-6 h-6 rounded-full bg-brand-gradient text-white text-xs font-bold flex items-center justify-center shrink-0">{{ i + 1 }}</span>
          {{ step }}
        </div>
      </div>
    </section>

    <div v-if="loadError" class="rounded-xl bg-red-50 dark:bg-red-500/10 border border-red-200 dark:border-red-500/30 text-red-700 dark:text-red-300 text-sm px-4 py-3">
      {{ loadError }}
    </div>

    <div v-if="loading" class="grid grid-cols-2 sm:grid-cols-3 lg:grid-cols-5 gap-3">
      <div v-for="n in 5" :key="n" class="h-24 rounded-2xl bg-muted animate-pulse"></div>
    </div>

    <template v-else-if="stats">
      <div class="grid grid-cols-2 sm:grid-cols-3 lg:grid-cols-5 gap-3">
        <div class="surface rounded-2xl p-4 min-w-0">
          <p class="text-xs text-muted-foreground whitespace-nowrap">搜集表单</p>
          <p class="text-xl font-extrabold text-brand-600 dark:text-brand-400 mt-0.5 sm:text-2xl sm:mt-1">{{ stats.total_collections }}</p>
        </div>
        <div class="surface rounded-2xl p-4 min-w-0">
          <p class="text-xs text-muted-foreground whitespace-nowrap">全部记录</p>
          <p class="text-xl font-extrabold text-foreground mt-0.5 sm:text-2xl sm:mt-1">{{ stats.total_records }}</p>
        </div>
        <div class="surface rounded-2xl p-4 min-w-0">
          <p class="text-xs text-muted-foreground whitespace-nowrap">待审</p>
          <p class="text-xl font-extrabold text-amber-600 dark:text-amber-400 mt-0.5 sm:text-2xl sm:mt-1">{{ stats.status_counts.pending }}</p>
        </div>
        <div class="surface rounded-2xl p-4 min-w-0">
          <p class="text-xs text-muted-foreground whitespace-nowrap">有效</p>
          <p class="text-xl font-extrabold text-emerald-600 dark:text-emerald-400 mt-0.5 sm:text-2xl sm:mt-1">{{ stats.status_counts.valid }}</p>
        </div>
        <div class="surface rounded-2xl p-4 min-w-0 col-span-2 sm:col-span-1">
          <p class="text-xs text-muted-foreground whitespace-nowrap">无效</p>
          <p class="text-xl font-extrabold text-red-600 dark:text-red-400 mt-0.5 sm:text-2xl sm:mt-1">{{ stats.status_counts.invalid }}</p>
        </div>
      </div>

      <div class="grid grid-cols-1 xl:grid-cols-[minmax(0,1.4fr)_minmax(320px,0.8fr)] gap-4">
        <CollectionBarChart :items="stats.collections.slice(0, 6)" />
        <StatusDonutChart :counts="stats.status_counts" />
      </div>

      <TrendBarChart :trend="stats.trend" />
    </template>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { getDashboardStats, type DashboardStats } from '../api/collect'
import { useAuthStore } from '../stores/auth'
import CollectionBarChart from '../components/dashboard/CollectionBarChart.vue'
import StatusDonutChart from '../components/dashboard/StatusDonutChart.vue'
import TrendBarChart from '../components/dashboard/TrendBarChart.vue'

const authStore = useAuthStore()
const stats = ref<DashboardStats | null>(null)
const loading = ref(true)
const loadError = ref('')

const greeting = computed(() => {
  const hour = new Date().getHours()
  if (hour < 6) return '夜深了'
  if (hour < 12) return '早上好'
  if (hour < 18) return '下午好'
  return '晚上好'
})

const steps = [
  '设计表单字段与填写设置',
  '分享链接或二维码给队员',
  '队员各自填写、上传附件',
  '审核记录，按状态导出打印',
]

async function loadStats() {
  loading.value = true
  loadError.value = ''
  try {
    const res = await getDashboardStats()
    if (res.data?.code === 0) {
      stats.value = res.data.data
    } else {
      loadError.value = res.data?.message || '加载首页统计失败'
    }
  } catch {
    loadError.value = '加载首页统计失败，请重试'
  } finally {
    loading.value = false
  }
}

onMounted(loadStats)
</script>
