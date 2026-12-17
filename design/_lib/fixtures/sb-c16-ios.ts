import type { Snapshot } from "../../platforms/web/views/record-surfaces"

export const runs: Snapshot[] = [
  {
    id: 'SG-482', title: 'Release feed worker', state: 'Running',
    updated: '2026-12-14T15:42:00Z', relationship: 'Sky Route · Production',
    fields: { Stage: 'Pull request', Output: 'Worker image', 'Run key': 'feed-482' },
    evidence: 'The new worker replayed the release feed without dropping events. Review is in progress.',
    history: 'The author added a retry limit after the first replay stalled.',
  },
  {
    id: 'SG-481', title: 'Replay simulator', state: 'Running',
    updated: '2026-12-14T15:38:00Z', relationship: 'Sky Route · Staging',
    fields: { Stage: 'Author', Output: 'Test bundle', 'Run key': 'sim-481' },
    evidence: 'The simulator reproduced the reconnect delay. The author is checking a shorter retry interval.',
    history: 'A staging session lost its connection during a level change.',
  },
]
export const counts = { Running: runs.length, 'Active alarms': 1, Shelved: 0,
  'Suppressed by design': 0, 'Out of service': 0, Disabled: 0 }
export const incident = 'Production downloads are failing after the signing certificate expired.'
export const refreshed = '2026-12-14T15:44:00Z'
export const simulator = {
  title: 'Build · Replay simulator', path: ['Launch', 'Author'],
  queues: { Author: [3, 12, 45, 0] } as Record<string, [number, number, number, number]>,
}
