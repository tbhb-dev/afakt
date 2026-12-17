export const sample = {
  created: '2026-12-14T11:08:00Z',
  priorStart: '2026-12-14T12:00:00Z',
  start: '2026-12-14T13:00:00Z',
  incident: '2026-12-14T13:10:00Z',
  deploy: '2026-12-14T13:20:00Z',
  timeout: '2026-12-14T13:24:00Z',
  midpoint: '2026-12-14T13:30:00Z',
  lastGood: '2026-12-14T13:40:00Z',
  acknowledged: '2026-12-14T13:42:00Z',
  opened: '2026-12-14T13:45:00Z',
  retry: '2026-12-14T13:48:00Z',
  end: '2026-12-14T13:50:00Z',
  started: '2026-12-14T13:52:00Z',
  reported: '2026-12-14T14:00:00Z',
  reassign: '2026-12-14T14:05:00Z',
  comment: '2026-12-14T14:15:00Z',
  published: '2026-12-14T14:20:00Z',
  reviewed: '2026-12-14T14:28:00Z',
  attempt: '2026-12-14T14:30:00Z',
  moved: '2026-12-14T14:32:00Z',
  snapshot: '2026-12-14T14:40:00Z',
  secondDue: '2026-12-14T14:50:00Z',
  due: '2026-12-14T15:00:00Z',
  firstDue: '2026-12-14T15:10:00Z',
  fourthDue: '2026-12-14T15:45:00Z',
}

export const examples = [
  ['Before midnight UTC', '2026-12-13T23:55:00Z'],
  ['After midnight UTC', '2026-12-14T00:05:00Z'],
  ['Before the New York spring change', '2026-03-08T06:59:00Z'],
  ['One minute later', '2026-03-08T07:00:00Z'],
]

export function runnerTime(minutes: number) {
  return new Date(Date.parse(sample.start) + minutes * 60000).toISOString()
}
