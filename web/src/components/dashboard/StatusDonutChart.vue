<template>
  <section class="surface rounded-2xl p-5 sm:p-6">
    <div class="mb-5">
      <h3 class="font-bold text-foreground">审核状态分布</h3>
      <p class="text-xs text-muted-foreground mt-1">全部搜集记录的审核结果</p>
    </div>
    <div class="flex flex-col sm:flex-row items-center gap-6">
      <div class="relative w-36 h-36 rounded-full shrink-0" :style="{ background: donutBackground }">
        <div class="absolute inset-4 rounded-full bg-surface flex flex-col items-center justify-center shadow-inner">
          <span class="text-2xl font-extrabold text-foreground">{{ total }}</span>
          <span class="text-[11px] text-muted-foreground">全部记录</span>
        </div>
      </div>
      <div class="flex-1 w-full space-y-3">
        <div v-for="item in legend" :key="item.key" class="flex items-center gap-2 text-sm">
          <span class="w-2.5 h-2.5 rounded-full shrink-0" :style="{ background: item.color }"></span>
          <span class="text-muted-foreground">{{ item.label }}</span>
          <span class="flex-1"></span>
          <span class="font-semibold text-foreground tabular-nums">{{ item.count }}</span>
          <span class="w-10 text-right text-xs text-muted-foreground tabular-nums">{{ item.percent }}%</span>
        </div>
      </div>
    </div>
  </section>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import type { RecordStatus } from '../../api/collect'

const props = defineProps<{
  counts: Record<RecordStatus, number>
}>()

const total = computed(() => props.counts.pending + props.counts.valid + props.counts.invalid)
const pendingPercent = computed(() => total.value ? (props.counts.pending / total.value) * 100 : 0)
const validPercent = computed(() => total.value ? (props.counts.valid / total.value) * 100 : 0)
const invalidPercent = computed(() => total.value ? (props.counts.invalid / total.value) * 100 : 0)

const donutBackground = computed(() => {
  if (!total.value) return 'conic-gradient(hsl(var(--muted)) 0% 100%)'
  const p1 = pendingPercent.value
  const p2 = p1 + validPercent.value
  return `conic-gradient(#f59e0b 0% ${p1}%, #10b981 ${p1}% ${p2}%, #ef4444 ${p2}% 100%)`
})

const legend = computed(() => [
  { key: 'pending', label: '待审', count: props.counts.pending, percent: Math.round(pendingPercent.value), color: '#f59e0b' },
  { key: 'valid', label: '有效', count: props.counts.valid, percent: Math.round(validPercent.value), color: '#10b981' },
  { key: 'invalid', label: '无效', count: props.counts.invalid, percent: Math.round(invalidPercent.value), color: '#ef4444' },
])
</script>
