import { ref, type Ref } from 'vue'
import { updateRecordStatuses, type RecordItem, type RecordStatus } from '../api/collect'

interface RecordReviewOptions {
  reload: () => Promise<void>
  detail?: Ref<RecordItem | null>
}

/** 搜集记录共用审核逻辑：有效、驳回说明、批量审核与详情状态同步。 */
export function useRecordReview(options: RecordReviewOptions) {
  const selected = ref<Set<number>>(new Set())
  const batchBusy = ref(false)
  const error = ref('')

  const rejectVisible = ref(false)
  const rejectIds = ref<number[]>([])
  const rejectNote = ref('')
  const rejectError = ref('')

  async function setStatuses(ids: number[], next: RecordStatus, note = ''): Promise<boolean> {
    if (!ids.length || batchBusy.value) return false
    batchBusy.value = true
    error.value = ''
    try {
      const res = await updateRecordStatuses(ids, next, note)
      if (res.data?.code === 0) {
        selected.value.clear()
        await options.reload()
        const detail = options.detail?.value
        if (detail && ids.includes(detail.id)) {
          detail.status = next
          detail.review_note = next === 'invalid' ? note : ''
        }
        return true
      }
      error.value = res.data?.message || '设置状态失败'
      return false
    } catch {
      error.value = '设置状态失败，请重试'
      return false
    } finally {
      batchBusy.value = false
    }
  }

  function openReject(ids: number[]) {
    if (!ids.length) return
    rejectIds.value = ids
    rejectNote.value = ''
    rejectError.value = ''
    rejectVisible.value = true
  }

  async function confirmReject() {
    const note = rejectNote.value.trim()
    if (!note) {
      rejectError.value = '请填写驳回说明'
      return
    }
    const ok = await setStatuses(rejectIds.value, 'invalid', note)
    if (ok) rejectVisible.value = false
  }

  return {
    selected,
    batchBusy,
    error,
    rejectVisible,
    rejectIds,
    rejectNote,
    rejectError,
    setStatuses,
    openReject,
    confirmReject,
  }
}
