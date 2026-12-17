import type { Evidence } from '../../platforms/web/views/object-view'

export const at = (minute = 0) =>
  new Date(Date.UTC(2026, 11, 14, 16, minute)).toISOString()
export const issue: Evidence = {
  kind: 'Issue',
  id: 'SG-418',
  revision: 7,
  title: 'Restore checkpoint replay',
  mark: 'Routine',
  state: 'In progress',
  values: { Owner: 'Ada Chen', Repository: 'flightlab/flight' },
  relation: 'Flight controls · Winter migration',
  history: 'Reproduced a dropped checkpoint on reconnect',
  updated: at(-6),
}
export const steps = [
  [
    'Read',
    'flight/replay.ts',
    'Complete',
    'Replay resumes at the previous checkpoint.',
  ],
  [
    'Test',
    'reconnect.spec.ts',
    'Failed',
    'Expected checkpoint 42. Received 41.',
  ],
  ['Compare', 'replay traces', 'Waiting', 'Unknown'],
]
export const runs = [
  ['Replay audit', 'Trace reconnect', 'Running'],
  ['Replay audit', 'Collect logs', 'Waiting'],
  ['Replay audit', 'Verify patch', 'Queued'],
  ['Replay audit', 'Replay baseline', '✓ Ended · complete'],
  ['Route review', 'Compare headings', 'Stopping'],
  ['Route review', 'Read wind samples', '✓ Ended · failed'],
  ['Route review', 'Export route', '✓ Ended · stopped'],
  ['Route review', 'Sample drift', 'Unknown'],
]
export const commands = [
  ['Destinations', 'Inspect', 'Checkpoint replay'],
  ['Destinations', 'Open full page', 'Flight controls'],
  ['Actions', 'Stop', 'Trace reconnect'],
  ['Actions', 'Deploy', 'Flight controls', 'Release manager required'],
]
export const symptoms = [
  'Replay · Writer stalled',
  'Migration · Checkpoint missing',
  'Playback · Queue blocked',
]
export const modes = [
  'Ⅱ Shelved',
  'Suppressed by design',
  'Out of service',
  '⊘ Disabled',
]
export const tasks = [
  { title: issue.title, points: 5 },
  { title: 'Verify winter routes', points: 3 },
  { title: 'Collect drift traces', points: 0 },
  { title: 'Trim archived logs', points: 2 },
]
