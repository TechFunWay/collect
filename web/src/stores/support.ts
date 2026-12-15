import { defineStore } from 'pinia'
import { ref } from 'vue'
import { getVersion } from '../api/config'
import { checkUpdate, donateSupport, type UpdateInfo } from '../api/system'
import { supportPromptState } from '../utils/support'

// 已支持意图永久抑制自动提示；关闭与手动打开只抑制当前版本，升级后横幅重新出现。
const KEY_SUPPORTED_VERSION = 'collect.donate_supported_version'
const KEY_AUTO_PROMPT_VERSION = 'collect.donate_auto_prompt_version'
const KEY_BANNER_DISMISSED_VERSION = 'collect.donate_banner_dismissed_version'
const KEY_UPDATE_DISMISSED = 'collect.update_banner_dismissed'
const LEGACY_KEY_DISMISSED_VERSION = 'collect.donate_dismissed_version'
const LEGACY_KEY_DISMISSED_START = 'collect.donate_dismissed_start'
const LEGACY_KEY_BANNER_SEEN_VERSION = 'collect.donate_banner_seen_version'
const LEGACY_KEY_BANNER_DISMISSED = 'collect.donate_banner_dismissed'

function lsGet(key: string): string | null {
  try { return localStorage.getItem(key) } catch { return null }
}

function lsSet(key: string, value: string) {
  try { localStorage.setItem(key, value) } catch { /* 隐私模式下不可用，忽略 */ }
}

function lsRemove(key: string) {
  try { localStorage.removeItem(key) } catch { /* 隐私模式下不可用，忽略 */ }
}

function migrateLegacySupport() {
  // 旧 dismissed 只代表当前版本已提示，迁移为版本标记，绝不迁移成永久支持。
  const legacyAutoPromptVersion = lsGet(KEY_AUTO_PROMPT_VERSION) || lsGet(LEGACY_KEY_DISMISSED_VERSION)
  if (legacyAutoPromptVersion) lsSet(KEY_AUTO_PROMPT_VERSION, legacyAutoPromptVersion)

  const legacyBannerDismissedVersion = lsGet(KEY_BANNER_DISMISSED_VERSION)
    || lsGet(LEGACY_KEY_BANNER_SEEN_VERSION)
    || lsGet(LEGACY_KEY_BANNER_DISMISSED)
  if (legacyBannerDismissedVersion) lsSet(KEY_BANNER_DISMISSED_VERSION, legacyBannerDismissedVersion)

  // 含糊旧键不能永久屏蔽；只清理可证明属于 collect 的前缀键，裸键不动。
  const legacyKeys = [
    LEGACY_KEY_DISMISSED_VERSION,
    LEGACY_KEY_DISMISSED_START,
    LEGACY_KEY_BANNER_SEEN_VERSION,
    LEGACY_KEY_BANNER_DISMISSED,
    'collect.donate_prompt_seen',
    'collect.donate_support_seen',
    'collect.donate_prompt_dismissed',
  ]
  legacyKeys.forEach(lsRemove)
}

export const useSupportStore = defineStore('support', () => {
  const show = ref(false)
  const sending = ref(false)
  const errorText = ref('')
  const appVersion = ref('')
  const supportedVersion = ref(lsGet(KEY_SUPPORTED_VERSION) || '')
  const donateSupported = ref(false)
  const bannerVisible = ref(false)
  const updateInfo = ref<UpdateInfo | null>(null)
  const updateBannerVisible = ref(false)

  function hideBannerForVersion() {
    if (appVersion.value) lsSet(KEY_BANNER_DISMISSED_VERSION, appVersion.value)
    bannerVisible.value = false
  }

  function markAutoPromptVersion() {
    if (!appVersion.value) return
    lsSet(KEY_AUTO_PROMPT_VERSION, appVersion.value)
  }

  function markSupported() {
    supportedVersion.value = appVersion.value || 'unknown'
    lsSet(KEY_SUPPORTED_VERSION, supportedVersion.value)
    donateSupported.value = !!appVersion.value && supportedVersion.value === appVersion.value
    hideBannerForVersion()
  }

  function currentPromptState() {
    return supportPromptState({
      currentVersion: appVersion.value,
      supportedVersion: supportedVersion.value,
      dismissedVersion: lsGet(KEY_BANNER_DISMISSED_VERSION) || '',
      autoPromptVersion: lsGet(KEY_AUTO_PROMPT_VERSION) || '',
    })
  }

  function scheduleAutoPrompt() {
    if (!currentPromptState().autoPromptEligible) return
    window.setTimeout(() => {
      if (!currentPromptState().autoPromptEligible) return
      // 自动提示只记录版本，不写永久支持标记。
      lsSet(KEY_AUTO_PROMPT_VERSION, appVersion.value)
      show.value = true
    }, 1200)
  }

  async function init(isAdmin: boolean) {
    if (!isAdmin) return
    migrateLegacySupport()
    supportedVersion.value = lsGet(KEY_SUPPORTED_VERSION) || ''
    try {
      const res = await getVersion()
      if (res.data?.code === 0 && res.data.data) {
        appVersion.value = res.data.data.version || ''
      }
    } catch { /* 版本接口失败不影响使用，也不自动提示 */ }

    const promptState = currentPromptState()
    donateSupported.value = promptState.donateSupported
    bannerVisible.value = promptState.bannerVisible
    if (promptState.autoPromptEligible) scheduleAutoPrompt()
    maybeCheckUpdate()
  }

  function dismissBanner() {
    hideBannerForVersion()
    markAutoPromptVersion()
  }

  async function maybeCheckUpdate() {
    try {
      const res = await checkUpdate()
      if (res.data?.code === 0 && res.data.data?.has_update) {
        updateInfo.value = res.data.data
        if (lsGet(KEY_UPDATE_DISMISSED) !== res.data.data.latest) updateBannerVisible.value = true
      }
    } catch { /* 检查失败静默忽略 */ }
  }

  function dismissUpdateBanner() {
    updateBannerVisible.value = false
    if (updateInfo.value?.latest) lsSet(KEY_UPDATE_DISMISSED, updateInfo.value.latest)
  }

  function dismiss() {
    show.value = false
    errorText.value = ''
    markAutoPromptVersion()
  }

  async function confirmSupported(amount?: number): Promise<boolean> {
    // 永久标记已由 SupportModal 点击【已支持】时写入；金额上报失败也不撤销。
    sending.value = true
    errorText.value = ''
    let ok = false
    try {
      const res = await donateSupport(amount)
      ok = res.status === 200 && res.data?.code === 0 && res.data?.data?.ok === true
    } catch {
      ok = false
    }
    sending.value = false
    if (ok) {
      hideBannerForVersion()
      show.value = false
    } else {
      errorText.value = '发送失败，请稍后重试（不影响你的支持 ❤）'
    }
    return ok
  }

  function open() {
    errorText.value = ''
    hideBannerForVersion()
    markAutoPromptVersion()
    show.value = true
  }

  return {
    show, sending, errorText, donateSupported, appVersion, supportedVersion,
    bannerVisible, updateInfo, updateBannerVisible, markSupported,
    init, dismiss, dismissBanner, dismissUpdateBanner, confirmSupported, open,
  }
})
