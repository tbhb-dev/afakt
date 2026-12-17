export const weeks = ['Nov 2–8', 'Nov 9–15', 'Nov 16–22', 'Nov 23–29', 'Nov 30–Dec 6', 'Dec 7–13']
export const accepted = [5, 7, 6, 8, 7, 8]
export const cutoff = '2026-12-14T00:00:00Z'
export const needs = [
  'Resume a suspended flight',
  'Restore controller bindings',
  'Sync squad invitations',
  'Retain replay markers',
  'Export flight history',
  'Recover an offline save',
  'Preserve audio preferences',
  'Reconnect a spectator',
  'Restore a shared route',
  'Sync cloud checkpoints',
]
export const queue = [
  { name: 'Restore a shared route', wait: 195, eligible: 0, reason: 'Map schema approval pending' },
  { name: 'Sync cloud checkpoints', wait: 144, eligible: 0, reason: 'Storage migration pending' },
  { name: 'Retry a lobby join', wait: 52, eligible: 0, reason: 'Lobby contract pending' },
]
export const charges = [
  { run: 'flight-821', units: 2300, origin: 'Replay export' },
  { run: 'flight-838', units: 1700, origin: 'Replay export' },
  { run: 'flight-849', units: 2100, origin: 'Controller pairing' },
  { run: 'flight-862', units: 1100, origin: 'Failed launch' },
]
export const saved = ['Weekly acceptance review', 'Unattended acceptance by week']
export const reviewCharges = [{ run: 'flight-892', units: 840, origin: 'Checkpoint repair' }]
export const account = 'Studio North'
export const model = 'Atlas 3'
export const allowance = 10000
