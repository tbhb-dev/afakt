export const observed = '2026-12-14T15:38:12Z'
export const lastGood = '2026-12-14T15:26:12Z'

export const emptyResults: Record<string, string> = {
  'Issue list': 'No issues in this project. Create the first issue to start planning.',
  'Issue detail': 'No issue matches this reference. Check the issue number in the project list.',
  'PR detail': 'No pull request matches this branch. Check the source branch.',
  Overview: 'No completed work this week. Choose an earlier week for review.',
  'Explore and query': 'No results for this comparison. Widen the date range.',
  'Metric detail': 'No eligible checks in this period. Select a week with completed checks.',
  'Inspect contributors': 'No contributors match this metric. Clear the route filter.',
  'Flow measures': 'No completed runs in this period. Extend the observation window.',
  'Model usage and costs': 'No charges for this role. Include all roles to review account usage.',
  'Objectives and key results': 'No objectives for this quarter. Select a quarter with published targets.',
  'Reports and saved views': 'No saved reports or views. Save a query from Explore and query.',
}

export const incidents = [
  { priority: 1, cause: 'Production writes are failing', affected: 18, unit: 'sessions', onset: '2026-12-14T15:36:00Z', owner: 'Ada Chen', action: 'Switch to the standby database now to prevent lost updates.', evidence: 'Primary failed both automatic reconnects. Session writes are queued.' },
  { priority: 2, cause: 'Signing certificate expires', affected: 7, unit: 'releases', onset: '2026-12-14T15:35:00Z', owner: 'Sam Park', action: 'Rotate the certificate within 20 minutes to keep releases moving.', evidence: 'Renewal failed twice. The issuer rejected the service identity.' },
  { priority: 3, cause: 'Runner cache volume is filling', affected: 12, unit: 'workers', onset: '2026-12-14T15:37:00Z', owner: 'Lin Zhou', action: 'Clear expired snapshots at the next daily review to avoid build delays.', evidence: 'Scheduled cleanup retried once. Old snapshots still hold the volume.' },
] as const
