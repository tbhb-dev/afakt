export const runs = [
  {
    id: 'RUN-8421', title: 'Publish release feed', state: 'Held',
    fields: { Stage: 'Publish', Agent: 'Ada Chen' },
    updated: '2026-12-14T08:48:00Z', revision: 'r42', relationship: 'SG-179',
    evidence: 'No response after 30 s on both attempts.',
    history: 'Retry budget exhausted',
  },
  {
    id: 'RUN-8420', title: 'Verify update signature', state: 'Passed',
    fields: { Stage: 'Sign', Agent: 'Mina Park' },
    updated: '2026-12-14T08:42:00Z', revision: 'r42', relationship: 'SG-179',
    evidence: 'The signature matches the release key.',
    history: 'Signature verified', result: 'Ready to publish',
  },
]
export const expiry = '2026-12-14T09:03:00Z'
export const firstAttempt = '2026-12-14T08:46:00Z'
export const incident = 'The production release feed stopped responding.'
export const deviceCode = 'GZTP-WQKM'
