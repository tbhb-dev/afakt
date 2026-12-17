const digest = 'sha256:df48ac72d9689f682b20c87d464c28f9abe486705f2de02ed945d968c25c9831'

export const request = 'Can players resume a flight after losing their connection?'
export const records = [
  {
    kind: 'Plan', id: '#410', title: 'Recover interrupted flights', state: 'Routine', status: 'Active',
    reply: 'I put reconnect recovery first in the flight reliability plan.',
    facts: { Priority: '1 · Highest', Owner: 'Flight systems', Goal: 'Restore the last checkpoint without losing fuel.' },
    action: 'Inspect first issue', next: 'Issue',
  },
  {
    kind: 'Issue', id: '#416', title: 'Restore the last saved checkpoint', state: 'Routine', status: 'Open',
    reply: 'I traced the lost progress to a stale checkpoint after reconnect.',
    facts: { Type: 'Defect', Phase: 'Work', Assignee: 'Mina Patel', Acceptance: 'Resume at the saved position with the same fuel.' },
    action: 'Inspect fix', next: 'Pull request',
  },
  {
    kind: 'Run', id: 'R-8621', title: 'Replay a dropped connection', state: 'Ended', status: 'Passed',
    reply: 'The replay restored the saved position and fuel on both clients.',
    facts: { Head: '7e42c1a', Host: 'mac-runner-04', Duration: '3 min 18 s', Result: 'Desktop and phone passed' },
    action: 'Review pull request', next: 'Pull request',
  },
  {
    kind: 'Pull request', id: '#428', title: 'Read the checkpoint before reconnecting', state: 'Decision', status: 'Ready for review',
    reply: 'The fix passed the replay checks. The latest commit still needs review.',
    facts: { Head: 'fix/resume · 7e42c1a', Base: 'main', Checks: 'Replay and type checks passed', 'Review at head': 'Pending · Mina approved 5bd83f2 before the last push.' },
    action: 'Inspect check run', next: 'Run',
  },
  {
    kind: 'Release', id: 'v2.8.1', title: 'Flight server', state: 'Ended', status: 'Published',
    reply: 'Both registries have the same flight server image. I checked the version in production.',
    facts: { Source: 'main · 219ad82', 'Primary registry': digest, 'Recovery registry': digest },
    action: 'Compare deployment', next: 'Deployment',
  },
  {
    kind: 'Deployment', id: 'D-951', title: 'Flight server rollout', state: 'Watch', status: 'Drift detected',
    reply: 'One production replica still serves the previous version.',
    facts: { Environment: 'Production · us-east', Digest: digest, Intended: 'v2.8.1 on all replicas', Observed: 'Two on v2.8.1, one on v2.8.0' },
    action: 'Inspect incident', next: 'Incident',
  },
  {
    kind: 'Incident', id: 'INC-63', title: 'Reconnects lose flight progress', state: 'Alarm', status: 'Investigating',
    reply: 'Players are losing progress. Please check which replica is still serving the old version.',
    facts: { Severity: 'High', Alarm: 'Checkpoint restore failures above 5% · Acknowledged', Response: 'Drain the outdated replica and verify recovery.', Responder: 'Mina Patel' },
    action: 'Check deployment', next: 'Deployment',
  },
] as const
