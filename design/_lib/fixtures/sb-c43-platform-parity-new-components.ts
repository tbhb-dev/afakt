import { reconnect, retry } from './sb-c36-diff-viewer-component'
import { signedInAccount } from './sb-c42-account-and-sign-in-states'

export const review = 'Restore the last board after reconnecting'
export const runTitle = 'Run 4827 · Build the board client'
export const files = [
  { path: 'src/boards/session.ts', patch: reconnect, change: { status: 'Modified', added: 2, deleted: 1 } },
  { path: 'internal/boards/retry.go', patch: retry, change: { status: 'Modified', added: 1, deleted: 1 } },
] as const

export const accounts = {
  typical: signedInAccount,
  empty: { state: 'signed-out' },
  loading: { state: 'signing-in' },
  error: { state: 'unavailable' },
} as const
