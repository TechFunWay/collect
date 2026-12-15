import test from 'node:test'
import assert from 'node:assert/strict'
import { supportPromptState } from '../src/utils/support.ts'

test('support on an older version keeps the banner but permanently suppresses auto prompts', () => {
  const state = supportPromptState({
    currentVersion: '2.0.0',
    supportedVersion: '1.0.0',
    dismissedVersion: '',
    autoPromptVersion: '1.0.0',
  })
  assert.equal(state.donateSupported, false)
  assert.equal(state.bannerVisible, true)
  assert.equal(state.autoPromptEligible, false)
})

test('current-version support and dismissal suppress their respective prompts', () => {
  const supported = supportPromptState({
    currentVersion: '2.0.0',
    supportedVersion: '2.0.0',
    dismissedVersion: '',
    autoPromptVersion: '',
  })
  assert.deepEqual(supported, { donateSupported: true, bannerVisible: false, autoPromptEligible: false })

  const dismissed = supportPromptState({
    currentVersion: '2.0.0',
    supportedVersion: '1.0.0',
    dismissedVersion: '2.0.0',
    autoPromptVersion: '2.0.0',
  })
  assert.deepEqual(dismissed, { donateSupported: false, bannerVisible: false, autoPromptEligible: false })
})

test('unknown version never prompts automatically', () => {
  const state = supportPromptState({
    currentVersion: '',
    supportedVersion: '1.0.0',
    dismissedVersion: '',
    autoPromptVersion: '',
  })
  assert.deepEqual(state, { donateSupported: false, bannerVisible: false, autoPromptEligible: false })
})
