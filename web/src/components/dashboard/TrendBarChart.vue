<template>
  <section class="surface rounded-2xl p-5 sm:p-6">
    <div class="flex items-center justify-between gap-3 mb-5">
      <div>
        <h3 class="font-bold text-foreground">近 14 天提交趋势</h3>
        <p class="text-xs text-muted-foreground mt-1">每天新增的搜集记录数量</p>
      </div>
      <span class="badge bg-muted text-muted-foreground">共 {{ total }} 条</span>
    </div>
    <div v-if="!trend.length" class="py-12 text-center text-sm text-muted-foreground">暂无趋势数据</div>
    <div v-else class="flex items-end gap-1.5 sm:gap-3 h-44">
      <div v-for="(item, index) in trend" :key="item.date" class="flex-1 min-w-0 flex flex-col items-center gap-2" :title="`${item.date}：${item.count} 条`">
        <div class="w-full flex-1 flex items-end">
          <div class="w-full rounded-t-lg bg-brand-gradient transition-all" :class="item.count ? '' : 'bg-muted'" :style="{ height: `${heightPercent(item.count)}%` }"></div>
        </div>
        <span class="text-[10px] text-muted-foreground tabular-nums">{{ item.date.slice(8) }}</span>
        <span v-if="item.count" class="text-[10px] font-semibold text-foreground tabular-nums">{{ item.count }}</span>
        <span v-else class="text-[10px] text-transparent">0</span>
      </div>
    </div>
  </section>
</template>

<script setup lang="ts">
import { computed } from 'vue'

const props = defineProps<{
  trend: Array<{ date: string; count: number }>
}>()

const total = computed(() => props.trend.reduce((sum, item) => sum + item.count, 0))
const maxCount = computed(() => Math.max(1, ...props.trend.map((item) => item.count)))

function heightPercent(count: number) {
  return count > 0 ? Math.max(8, (count / maxCount.value) * 100) : 2
}
</script>
