<template>
  <div class="flex flex-wrap items-start justify-between gap-x-2 gap-y-1.5">
    <div class="min-w-0">
      <h1 class="text-lg font-display font-bold text-foreground sm:text-xl">{{ title }}</h1>
      <p v-if="description" class="text-xs text-muted-foreground mt-0.5 sm:text-sm sm:mt-1">{{ description }}</p>
    </div>
    <!-- 手机端动作区独占一行、按钮等宽拉伸且不低于触控标准；桌面原样内联 -->
    <div v-if="$slots.actions" class="flex w-full flex-wrap items-center gap-1.5 lg:w-auto lg:shrink-0 lg:gap-2 [&>*]:min-h-8">
      <slot name="actions" />
    </div>
  </div>
</template>

<script setup lang="ts">
withDefaults(
  defineProps<{
    title: string
    description?: string
  }>(),
  { description: '' },
)
</script>
