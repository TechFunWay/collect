<template>
  <Teleport to="body">
    <Transition name="modal">
      <div v-if="modelValue" class="fixed inset-0 z-50 flex items-center justify-center" @click.self="handleCancel">
        <div class="absolute inset-0 bg-black bg-opacity-50"></div>
        <div class="relative dialog-panel p-4 w-full max-w-sm mx-3 sm:p-6">
          <h3 class="text-base font-bold text-foreground mb-1.5 sm:text-lg sm:mb-2">{{ title }}</h3>
          <p class="text-xs text-muted-foreground mb-4 sm:text-sm sm:mb-6">{{ message }}</p>
          <div class="flex space-x-2">
            <button
              @click="handleCancel"
              class="min-h-9 flex-1 px-3 rounded-lg border border-border text-foreground hover:bg-muted transition-colors text-xs font-medium sm:min-h-10 sm:px-4 sm:text-sm"
            >
              取消
            </button>
            <button
              @click="handleConfirm"
              :class="[
                'min-h-9 flex-1 px-3 rounded-lg text-white text-xs font-medium transition-colors active:scale-[0.98] sm:min-h-10 sm:px-4 sm:text-sm',
                confirmType === 'danger' ? 'bg-destructive hover:brightness-110' : 'bg-primary hover:brightness-110'
              ]"
            >
              {{ confirmText }}
            </button>
          </div>
        </div>
      </div>
    </Transition>
  </Teleport>
</template>

<script setup lang="ts">
const props = withDefaults(defineProps<{
  modelValue: boolean
  title?: string
  message?: string
  confirmText?: string
  confirmType?: 'primary' | 'danger'
}>(), {
  title: '确认',
  message: '确定要执行此操作吗？',
  confirmText: '确认',
  confirmType: 'primary',
})

const emit = defineEmits<{
  'update:modelValue': [value: boolean]
  'confirm': []
  'cancel': []
}>()

function handleConfirm() {
  emit('update:modelValue', false)
  emit('confirm')
}

function handleCancel() {
  emit('update:modelValue', false)
  emit('cancel')
}
</script>

<style scoped>
.modal-enter-active,
.modal-leave-active {
  transition: all 0.3s ease;
}
.modal-enter-from,
.modal-leave-to {
  opacity: 0;
}
</style>