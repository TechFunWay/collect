export interface SupportPromptInput {
  currentVersion: string
  supportedVersion: string
  dismissedVersion: string
  autoPromptVersion: string
}

export interface SupportPromptState {
  donateSupported: boolean
  bannerVisible: boolean
  autoPromptEligible: boolean
}

export function supportPromptState(input: SupportPromptInput): SupportPromptState {
  const currentVersion = input.currentVersion.trim()
  const donateSupported = !!currentVersion && input.supportedVersion.trim() === currentVersion
  const bannerVisible = !!currentVersion && !donateSupported && input.dismissedVersion.trim() !== currentVersion
  // supportedVersion 的存在本身就是永久已支持标记：升级后只重新展示横幅，不再自动弹。
  const autoPromptEligible = !!currentVersion
    && !input.supportedVersion.trim()
    && input.autoPromptVersion.trim() !== currentVersion
  return { donateSupported, bannerVisible, autoPromptEligible }
}
