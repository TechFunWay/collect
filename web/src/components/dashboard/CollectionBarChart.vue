<template>
  <section class="surface rounded-2xl p-5 sm:p-6">
    <div class="flex items-center justify-between gap-3 mb-5">
      <div>
        <h3 class="font-bold text-foreground">各搜集提交量</h3>
        <p class="text-xs text-muted-foreground mt-1">按提交记录数排序，显示前 6 个搜集</p>
      </div>
      <span class="badge bg-brand-50 dark:bg-brand-500/15 text-brand-700 dark:text-brand-300">{{ items.length }} 个搜集</span>
    </div>
    <div v-if="!items.length" class="py-12 text-center text-sm text-muted-foreground">暂无搜集数据</div>
    <div v-else class="space-y-3.5">
      <div v-for="item in items" :key="item.id" class="flex items-center gap-3">
        <span class="w-28 sm:w-40 shrink-0 truncate text-sm text-foreground" :title="item.title">{{ item.title }}</span>
        <div class="flex-1 h-2.5 rounded-full bg-muted overflow-hidden">
          <div class="h-full rounded-full bg-brand-gradient transition-all" :style="{ width: `${percent(item.response_count)}%` }"></div>
        </div>
        <span class="w-10 text-right text-sm font-semibold text-foreground tabular-nums">{{ item.response_count }}</span>
      </div>
    </div>
  </section>
</template>

<script setup lang="ts">
import { computed } from 'vue'

const props = defineProps<{
  items: Array<{ id: number; title: string; status: string; response_count: number }>
}>()

const maxCount = computed(() => Math.max(1, ...props.items.map((item) => item.response_count)))

function percent(count: number) {
  return Math.max(count > 0 ? 4 : 0, (count / maxCount.value) * 100)
}
</script>
