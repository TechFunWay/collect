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
  const autoPromptEligible = !!currentVersion && !donateSupported && input.autoPromptVersion.trim() !== currentVersion
  return { donateSupported, bannerVisible, autoPromptEligible }
}
