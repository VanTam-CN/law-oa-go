import production from './playwright.c10-sw.config'

export default { ...production, testMatch: 'startup-retry.spec.ts' }
