<template>
  <Teleport to="body">
    <Transition name="modal">
      <div v-if="modelValue" class="fixed inset-0 z-50 flex items-end justify-center lg:items-center lg:p-4" @keydown.esc="handleClose">
        <button class="absolute inset-0 cursor-default bg-black/55" aria-label="关闭弹窗" @click="handleClose"></button>
        <div
          ref="dialogRef"
          role="dialog"
          aria-modal="true"
          :aria-labelledby="titleId"
          tabindex="-1"
          class="modal-panel relative w-full max-w-lg overflow-auto rounded-t-2xl px-3 pb-3 pt-1.5 text-foreground surface shadow-xl outline-none lg:max-h-[90vh] lg:rounded-2xl lg:p-6"
        >
          <!-- 把手：手机端底部抽屉的视觉暗示，桌面隐藏 -->
          <div class="mx-auto mb-1.5 h-1 w-8 rounded-full bg-muted-foreground/30 lg:hidden" aria-hidden="true"></div>
          <div class="mb-2 flex min-h-8 items-center justify-between lg:mb-4">
            <h3 :id="titleId" class="text-base font-bold text-foreground lg:text-lg">{{ title }}</h3>
            <button v-if="closable !== false" @click="handleClose" class="icon-button -mr-2" aria-label="关闭">
              <svg class="w-5 h-5" fill="none" stroke="currentColor" viewBox="0 0 24 24"><path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M6 18L18 6M6 6l12 12" /></svg>
            </button>
          </div>
          <div>
            <slot />
          </div>
        </div>
      </div>
    </Transition>
  </Teleport>
</template>

<script setup lang="ts">
import { computed, nextTick, ref, watch } from 'vue'

// closable 必须显式给默认值 true：Vue 对 Boolean 型 prop 缺省时强转为 false，
// 不设默认值会让所有未传参的弹窗失去关闭按钮与 ESC/遮罩关闭。
const props = withDefaults(defineProps<{
  modelValue: boolean
  title?: string
  closable?: boolean
}>(), { title: '', closable: true })

const emit = defineEmits<{
  'update:modelValue': [value: boolean]
}>()

const titleId = computed(() => `modal-title-${String(props.title || 'dialog').replace(/\s+/g, '-')}`)
const dialogRef = ref<HTMLElement | null>(null)
watch(() => props.modelValue, async (value) => {
  if (value) {
    await nextTick()
    dialogRef.value?.focus()
  }
})

function handleClose() {
  if (props.closable !== false) {
    emit('update:modelValue', false)
  }
}
</script>

<style scoped>
/* 手机端从底部滑入（底部抽屉），桌面端缩放淡入（居中弹窗） */
.modal-enter-active,
.modal-leave-active {
  transition: opacity 0.2s ease;
}
.modal-enter-from,
.modal-leave-to {
  opacity: 0;
}
.modal-enter-active .modal-panel {
  transition: transform 0.25s cubic-bezier(0.16, 1, 0.3, 1);
}
.modal-leave-active .modal-panel {
  transition: transform 0.15s ease-in;
}
.modal-enter-from .modal-panel,
.modal-leave-to .modal-panel {
  transform: translateY(100%);
}

.modal-panel {
  max-height: 92dvh;
  padding-bottom: max(1rem, env(safe-area-inset-bottom));
}

@media (min-width: 1024px) {
  .modal-enter-from .modal-panel,
  .modal-leave-to .modal-panel {
    transform: scale(0.96);
  }
}
</style>
