export type Scenario = 'typical' | 'busy' | 'early'

export const head = '9b46ad2'
export const base = '2e163ca'
export const title = 'Restore the selected board after reconnecting'
export const longTitle = 'Restore the selected board, filters and scroll position when a workspace reconnects after a network interruption'
export const checks = [
  ['Board tests', '2026-12-14T14:21:00Z', '42s', '38 tests passed'],
  ['Type check', '2026-12-14T14:21:00Z', '18s', 'No type errors'],
  ['Accessibility', '2026-12-14T14:22:00Z', '53s', '12 views checked, no violations'],
  ['Reconnect tests', '2026-12-14T14:23:00Z', '36s', 'Expected board 17, received board 1'],
  ['Lint', '2026-12-14T14:21:00Z', '12s', 'No warnings'],
  ['Web build', '2026-12-14T14:21:00Z', '54s', 'Built 32 modules'],
  ['API tests', '2026-12-14T14:22:00Z', '28s', '74 tests passed'],
  ['Visual comparison', '2026-12-14T14:23:00Z', '45s', '12 snapshots matched'],
  ['Migration tests', '2026-12-14T14:22:00Z', '21s', '6 migrations applied'],
  ['Bundle size', '2026-12-14T14:22:00Z', '14s', '182 KB of 200 KB'],
]
export const commits = [
  [head, 'Restore the last board on reconnect', '2026-12-14T14:20:00Z'],
  ['f419c80', 'Remember the active board', '2026-12-14T14:07:00Z'],
]
