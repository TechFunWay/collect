import {
  defineStore
} from 'pinia'
import {
  ref,
  computed
} from 'vue'
import { updateConfig } from '../api/config'
import { SK } from '../utils/storage-keys'

export type ThemeMode = 'light' | 'dark' | 'system'
export type ThemeBrand = 'default'  // extend this union when adding brand-* palettes

const STORAGE_MODE = 'collect-theme-mode'
const STORAGE_BRAND = 'collect-theme-brand'
// 用户是否在界面上**显式**选过主题。用来区分「本地没动过、该听服务端」与
// 「本地选过、服务端还是默认值」两种情况，避免 init 把用户的选择覆盖回去（BUG-031）。
const STORAGE_MODE_MANUAL = 'collect-theme-mode-manual'

function readStoredMode(): ThemeMode {
  const v = localStorage.getItem(STORAGE_MODE)
  return v === 'light' || v === 'dark' || v === 'system' ? v : 'system'
}

function readStoredBrand(): ThemeBrand {
  const v = localStorage.getItem(STORAGE_BRAND)
  return (v as ThemeBrand) || 'default'
}

const systemDark = ref(
  typeof window !== 'undefined'
    && window.matchMedia('(prefers-color-scheme: dark)').matches,
)

if (typeof window !== 'undefined') {
  window.matchMedia('(prefers-color-scheme: dark)')
    .addEventListener('change', e => { systemDark.value = e.matches })
}

export const useThemeStore = defineStore('theme', () => {
  const mode = ref<ThemeMode>(readStoredMode())
  const brand = ref<ThemeBrand>(readStoredBrand())

  // isDark tracks mode AND the OS preference (via systemDark ref) so
  // consumers bound to it update when the OS theme flips in 'system'.
  const isDark = computed(() =>
    mode.value === 'dark' || (mode.value === 'system' && systemDark.value),
  )

  function resolveDark(): boolean {
    if (mode.value === 'dark') return true
    if (mode.value === 'light') return false
    return systemDark.value
  }

  function apply() {
    const root = document.documentElement
    root.classList.toggle('dark', resolveDark())

    for (const cls of Array.from(root.classList)) {
      if (cls.startsWith('brand-') && cls !== `brand-${brand.value}`) {
        root.classList.remove(cls)
      }
    }
    if (brand.value !== 'default') {
      root.classList.add(`brand-${brand.value}`)
    }
  }

  /**
   * persistMode 把主题写回服务端用户配置，与「偏好设置」页保存 theme_mode 同源。
   * 未登录（无令牌）时静默跳过——本地已生效，登录后再由 syncManualChoice 补写。
   */
  function persistMode(m: ThemeMode) {
    try {
      if (!localStorage.getItem(SK.token)) return
      updateConfig('theme_mode', m).catch(() => {
        /* 网络或服务端失败不影响本地观感，保留手动标记等下次同步 */
      })
    } catch {
      /* localStorage 不可用时忽略 */
    }
  }

  function setMode(m: ThemeMode, fromUser = false) {
    mode.value = m
    localStorage.setItem(STORAGE_MODE, m)
    if (fromUser) {
      localStorage.setItem(STORAGE_MODE_MANUAL, '1')
      persistMode(m)
    }
    apply()
  }

  /**
   * syncManualChoice 在初始化读到服务端值与本地不一致时调用：
   * 本地是用户显式选过的一律以本地为准并补写服务端；否则接受服务端值。
   */
  function syncManualChoice(serverMode: ThemeMode) {
    if (!localStorage.getItem(STORAGE_MODE_MANUAL)) {
      setMode(serverMode)
      return
    }
    persistMode(mode.value)
  }

  function clearManualChoice() {
    localStorage.removeItem(STORAGE_MODE_MANUAL)
  }

  function setBrand(b: ThemeBrand) {
    brand.value = b
    localStorage.setItem(STORAGE_BRAND, b)
    apply()
  }

  // 3-state cycle documented in AGENTS.md. Components should call this so
  // the cycle stays in one place.
  function toggle() {
    const next: ThemeMode = mode.value === 'dark'
      ? 'light'
      : mode.value === 'light'
        ? 'system'
        : 'dark'
    setMode(next, true)
  }

  apply()

  return { mode, brand, isDark, toggle, setMode, setBrand, apply, syncManualChoice, clearManualChoice }
})