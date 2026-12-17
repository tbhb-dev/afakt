import { windows } from './sb-c10-patterns'

export const revisedWindows = windows.map((row, i) =>
  i === 2
    ? [...row.slice(0, 3), '2026-12-23', ...row.slice(4), 'South receiver needs a second cold start']
    : row,
)

export const traceNames = [
  'Polar approach',
  'Standby handover',
  'Checkpoint recovery',
  'First position after reconnect',
]

export const replayTasks = [
  'Verify polar replay',
  'Capture the last confirmed position before the north receiver disconnects',
  'Compare checkpoint signatures',
  'Restart the standby receiver',
  'Measure time to first position',
  'Publish the signed replay trace',
]

export const draftComment = 'The standby trace still shows a gap after reconnect. Can we repeat the cold start?'
export const autumnChange = ['2026-11-01T05:30:00Z', '2026-11-01T06:30:00Z']

export const comparisons = {
  Catalog: [
    ['Navigation', 'Release 1.6 · Staging degraded · Production healthy'],
    ['Flight recorder', 'Release 2.1 · Production healthy'],
  ],
  Hosts: [
    ['North receiver', 'Four cores · Read access · Online'],
    ['South receiver', 'Eight cores · Read access · Maintenance'],
  ],
  'Metric detail': [
    ['North queue', 'December · 18 min · Limit 20 min'],
    ['South queue', 'December · 23 min · Limit 20 min'],
  ],
  'Decision records': [
    ['Retain the last checkpoint', 'Revision 4 · Accepted · Recovery'],
    ['Rotate replay keys', 'Revision 2 · Proposed · Verification'],
  ],
  'Reading a document': [
    ['Receiver recovery', 'Revision 4 · Restore the last signed position before accepting new packets.'],
    ['Pilot handover', 'Revision 7 · Check both receivers before switching the flight feed.'],
  ],
}
