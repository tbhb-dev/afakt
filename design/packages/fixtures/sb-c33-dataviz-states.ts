export const series = {
  queue: [12, 18, 29, 67, 52, 38, 31],
  prior: [9, 11, 16, 22, 28, 26, 19],
  forecast: [11, 15, 23, 32, 41, 44, 48],
  gap: [12, 18, null, null, 52, 38, 31],
  stale: [12, 18, 29, 67, 52, null, null],
  zero: [4, 3, 2, 3, 2, 1, 0],
  empty: Array(7).fill(null),
  first: [null, null, null, null, null, null, 9],
  spike: [7, 8, 11, 1240, 10, 8, 6],
  slots: [2, 4, 4, 6, 3, null, null],
  occupied: [3, 3, 3, null, 6, 6, 6],
  policy: [45, 45, 45, 60, 60, 60, 60],
  latency: [84, 99, null, 510, 120, 91, 85],
  merges: [3, 5, 8, 6, 9, 10, 12],
  cost: [18, 21, 24, 19, 28, 30, 32],
  depth: [2, 6, 3, 7, 9, 4, 3],
  partial: [12, 18, 29, 34],
  matched: [9, 11, 16, 22],
}
export const lanes = ['Author', 'Build', 'Review', 'Merge', 'Deploy', 'Verify']
export const agesByLane = [
  series.prior,
  series.queue,
  series.forecast,
  series.zero,
  series.gap,
  series.first,
]
export const bins = [7, 24, 15, 6, 2, 0, 1]
export const comparisons: Record<string, [string, string, number, number, string, string]> = {
  Products: [
    'API errors per 1,000 requests',
    'Before / after',
    18,
    4,
    'Release 42',
    'Production · Search API rollout',
  ],
  Intent: [
    'Reply age in minutes',
    'Ada / Sam',
    34,
    12,
    'Question thread',
    'Sam needs the release scope',
  ],
  Planning: [
    'Cycle work in points',
    'Remaining / capacity',
    42,
    36,
    'Cycle board',
    'Search migration needs six more points',
  ],
  Factory: [
    'Review age in minutes',
    'Oldest / limit',
    52,
    60,
    'Review queue',
    'Release feed · Awaiting sign-off',
  ],
  Platform: [
    'Runner slots',
    'Demand / available',
    27,
    24,
    'Runner pool',
    'Three failed claims · Linux',
  ],
  Insights: [
    'Build cost in USD',
    'Prior hour / last hour',
    24,
    32,
    'Cost samples',
    'Final merges rose from 8 to 12',
  ],
  Knowledge: [
    'Reviews owned by Ada',
    'Overdue / due today',
    3,
    7,
    'Revision note',
    'Refresh the deployment standard',
  ],
}
export type Span = [string, string, string, number, number, string]
export const activity: Span[] = [
  ['Factory', 'Build 218', 'Complete', -5, 65, '9 min of shared wait'],
  ['Build 218', 'Run 31', 'Complete', 0, 56, 'Retry after 4 min'],
  ['Run 31', 'Wait A', 'Waiting', 1, 9, 'Slot unavailable'],
  ['Run 31', 'Wait B', 'Waiting', 4, 10, 'Same pool'],
  ['Run 31', 'Claim', 'Claimed', 9, 9, 'Slot 17'],
  ['Run 31', 'Attempt A', 'Failed', 10, 23, 'Exit code 1'],
  ['Run 31', 'Attempt B', 'Passed', 11, 21, 'Parallel check'],
  ['Run 31', 'Retry', 'Passed', 27, 54, 'Second attempt'],
  ['Run 31', 'Release', 'Released', 55, 55, 'Slot 17'],
  ['Pool', 'Incident', 'Recovered', 6, 35, 'Recovery confirmed'],
  ['Incident', 'Ack', 'Acknowledged', 18, 18, 'Still active'],
]
export const live: Span[] = [
  ['Build 221', 'Run 33', 'Running', 9, 60, 'Open at observation'],
  ['Run 33', 'Spawn', 'Failed spawn', 11, 11, 'No process'],
  ['Run 33', 'Retry', 'Running', 16, 60, 'Open at observation'],
  ['Build 222', 'Run 34', 'Contact lost', 21, 38, 'Unknown after last contact'],
  ['Pool', 'Incident', 'Running', 24, 60, 'No confirmed recovery'],
  ['Incident', 'Ack', 'Acknowledged', 30, 30, 'Still active'],
]
export type Edge = [string, string, string, boolean?]
export const graphs: Record<string, Edge[]> = {
  Cycle: [
    ['SG-176', 'Cycle 18', 'Board'],
    ['SG-179', 'Cycle 18', 'Feed', true],
  ],
  Factory: [
    ['Intake', 'Build', 'Admit'],
    ['Build', 'Review', 'Tests'],
    ['Review', 'Delivery', 'Approve'],
    ['Review', 'Build', 'Retry', true],
  ],
  Release: [
    ['Approval', 'Canary', 'Sign'],
    ['Canary', 'Rollout', 'Healthy'],
    ['Canary', 'Rollback', 'Errors', true],
  ],
  Planning: [
    ['Board', 'Milestone', 'Parent'],
    ['Feed', 'Milestone', 'Requires', true],
  ],
  Platform: [
    ['Host', 'API', 'Capacity'],
    ['Host', 'Worker', 'Capacity', true],
  ],
  Knowledge: [
    ['Standard', 'Guide', 'Citation'],
    ['Decision', 'Guide', 'Required', true],
  ],
}
export const pauses = [
  ['Ⅱ Shelved', 'Ada Chen', 'Runner drain', 5, 20],
  ['Suppressed by design', 'Deploy policy', 'Canary active', 22, 34],
  ['Out of service', 'Sam Park', 'Sensor service', 40, 58],
] as const
export const reviewAreas = [
  {
    name: 'Linux',
    title: 'Signing key expires',
    owner: 'Ada Chen',
    age: 52,
    samples: [16, 21, 28, 34, 41, 46, 52],
    deadline: 68,
    advice: 'Rotate the key before approving the release.',
  },
  {
    name: 'macOS',
    title: 'Artifact store full',
    owner: 'Sam Park',
    age: 38,
    samples: [7, 13, 19, 17, 25, 32, 38],
    deadline: 82,
    advice: 'Free space before restarting the upload.',
  },
]
