<template>
  <AuthShell :title="isRejected ? '审核未通过' : '账号待审核'" :subtitle="isRejected ? '请联系管理员了解详情' : '注册申请已提交，请等待管理员审核'">
    <div class="text-center space-y-5">
      <div class="mx-auto w-16 h-16 rounded-full flex items-center justify-center" :class="isRejected ? 'bg-red-500/15 text-red-300' : 'bg-amber-500/15 text-amber-300'">
        <svg v-if="isRejected" class="w-8 h-8" fill="none" stroke="currentColor" viewBox="0 0 24 24"><path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M6 18L18 6M6 6l12 12"/></svg>
        <svg v-else class="w-8 h-8" fill="none" stroke="currentColor" viewBox="0 0 24 24"><path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M12 8v4l3 2m6-2a9 9 0 11-18 0 9 9 0 0118 0z"/></svg>
      </div>
      <div class="space-y-2">
        <p class="text-white/85">当前账号：<span class="font-semibold text-white">{{ authStore.user?.username }}</span></p>
        <p class="text-sm text-white/55 leading-6">
          {{ isRejected ? '管理员未通过你的注册申请，如有疑问请联系管理员。' : '管理员审核通过后，你才能进入搜集通后台。审核期间无需重复注册。' }}
        </p>
      </div>
      <button type="button" class="w-full rounded-xl bg-white/10 border border-white/15 px-4 py-2.5 text-sm font-semibold text-white hover:bg-white/15 transition-colors disabled:opacity-60" :disabled="refreshing" @click="refresh">
        {{ refreshing ? '正在刷新…' : '刷新审核状态' }}
      </button>
      <button type="button" class="w-full min-h-10 text-sm text-white/55 hover:text-white transition-colors" @click="logout">退出登录</button>
    </div>
  </AuthShell>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { useRouter } from 'vue-router'
import AuthShell from '../components/auth/AuthShell.vue'
import { useAuthStore } from '../stores/auth'

const authStore = useAuthStore()
const router = useRouter()
const refreshing = ref(false)
const isRejected = computed(() => authStore.approvalStatus === 'rejected')

async function refresh() {
  if (refreshing.value) return
  refreshing.value = true
  authStore.resetInit()
  await authStore.init()
  refreshing.value = false
  if (authStore.isApproved) router.replace('/admin')
}

async function logout() {
  await authStore.endSession()
  router.replace('/login')
}
</script>
