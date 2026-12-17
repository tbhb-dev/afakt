const issues = [
  'Restore saved routes',
  'Retry stalled uploads',
  'Sync pilot profiles',
  'Cache flight plans',
  'Fix replay drift',
  'Preserve crew roles',
  'Index telemetry',
]
const checks = ['Web tests', 'Linux build', 'Type check', 'Replay tests', 'API contract']
export const runs = Array.from({ length: 10000 }, (_, i) => ({
  run: String(78431 - i),
  issue: issues[i % issues.length],
  check: checks[Math.floor(i / 3) % checks.length],
  result: i < 7 ? 'Running' : i % 13 === 0 ? 'Failed' : 'Passed',
  owner: ['Mira', 'Sam', 'Dev', 'Jo', 'Alex'][i % 5],
  start: new Date(Date.UTC(2026, 11, 14, 15) - i * 97000).toISOString(),
  branch: ['main', 'release', 'preview'][i % 3],
}))
export type Run = (typeof runs)[number]
