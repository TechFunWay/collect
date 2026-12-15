<template>
  <!-- 排序箭头：当前排序列显示实心箭头，其他列显示淡色双向箭头提示可点 -->
  <svg
    v-if="active"
    class="w-3 h-3 shrink-0 text-brand-600 dark:text-brand-400"
    fill="none"
    stroke="currentColor"
    viewBox="0 0 24 24"
    :aria-label="desc ? '当前降序' : '当前升序'"
  >
    <path
      stroke-linecap="round"
      stroke-linejoin="round"
      stroke-width="2.5"
      :d="desc ? 'M19 9l-7 7-7-7' : 'M5 15l7-7 7 7'"
    />
  </svg>
  <svg
    v-else
    class="w-3 h-3 shrink-0 opacity-30"
    fill="none"
    stroke="currentColor"
    viewBox="0 0 24 24"
    aria-label="可排序"
  >
    <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M8 9l4-4 4 4M8 15l4 4 4-4" />
  </svg>
</template>

<script setup lang="ts">
defineProps<{
  active: boolean
  desc: boolean
}>()
</script>
