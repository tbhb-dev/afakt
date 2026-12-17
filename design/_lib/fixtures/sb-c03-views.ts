import type { Evidence } from '../../platforms/web/views/object-view'

const updated = '2026-12-14T14:32:00Z'
const next = '2026-12-14T15:00:00Z'
const earlier = '2026-12-12T17:43:00Z'
const author = 'Person · Mina Park'
const operator = 'Person · Leon Ruiz'
const hash = '5eb1a7f016b412f5142b326080cd7889fd5f643d'
const tree = 'b736de9038c20dad8df480584b1e170f80426f02'
const digest = 'sha256:' + hash + tree.slice(0, 24)
const previous = 'sha256:' + tree + hash.slice(0, 24)

type Sample = [title: string, state: string, values: Evidence['values'], history: string, result?: string]

function group(kind: string, relation: string, fields: Evidence['values'], samples: Sample[]): Evidence[] {
  return samples.map(([title, state, overrides, history, result], index) => ({
    kind, title, state, relation, history, result, updated,
    id: kind.toUpperCase() + '-' + (418 + index),
    revision: state === 'Unknown' ? undefined : 6 + index,
    values: { ...fields, ...overrides },
    mark: state === 'Unknown' ? 'Unknown' : result ? 'Ended'
      : state === 'proposed question awaiting answer' ? 'Decision' : 'Routine',
    nextCheck: !result && state !== 'Unknown' ? next : undefined,
  }))
}

export const records = {
  commit: group('Commit', 'Repository · relay', {
    hash, author, tree, 'commit time': earlier,
  }, [
    ['Bound the retry queue', 'recorded', {}, 'Parent · ' + tree],
    ['Merge the delivery worker changes without dropping pending receipts during a rolling restart', 'recorded',
      { hash: tree, tree: hash }, 'Parents · ' + hash + ' and 8975cf82249c6bdd64ac0716128a98dd6da97256'],
    ['Recover detached snapshot', 'Unknown', { hash: undefined, author: undefined, tree: undefined }, 'Mirror is stale.'],
    ['Remove legacy transport', 'unreachable', { hash: '2f0a0127fc64ed143532bd61b125688b180defbf' }, 'Branch removed.', 'No remaining references'],
  ]),
  component: group('Component', 'Product · Relay', {
    'manifest path': 'services/router/package.json', maintainer: author, version: '3.8.2', 'manifest revision': hash,
  }, [
    ['Delivery router', 'registered', {}, 'Deployed artifact matches the manifest revision.'],
    ['Cross-region receipt reconciliation worker', 'supported', { 'manifest path': 'services/delivery/reconciliation/cross-region-receipt-worker/package.json' }, 'Artifact still uses revision ' + tree],
    ['Event archive', 'Unknown', { maintainer: undefined, version: undefined, 'manifest path': undefined }, 'Registry snapshot is stale.'],
    ['Webhook bridge', 'withdrawn', { 'manifest path': 'legacy/bridge/package.json' }, 'Last deployment removed.', 'Replaced by the router'],
  ]),
  configuration: group('Configuration', 'Deployment · Relay production', {
    'safe diff': 'Retry window · 30 s → 45 s', maintainer: author, target: 'Delivery worker', 'revision digest': digest,
  }, [
    ['Delivery retries', 'draft', {}, 'Compared with the active worker settings.'],
    ['Regional fallback for delayed acknowledgement receipts', 'applied', { 'safe diff': 'Fallback region · us-east-2 → us-west-2. Authentication settings redacted.' }, 'Observed region matches the requested region.'],
    ['Queue limits', 'Unknown', { 'safe diff': undefined, 'revision digest': undefined }, 'Host report is stale.'],
    ['Legacy backoff', 'replaced', { 'revision digest': previous }, 'Worker reloaded.', 'New retry policy active'],
  ]),
  credential: group('Credential', 'Account · Release publisher', {
    expiry: '2027-01-12T09:15:00Z', custodian: operator, scope: 'Publish release artifacts', 'rotation time': earlier,
  }, [
    ['Release signing', 'valid', {}, 'Publisher authenticated.'],
    ['Regional package registry replication service account', 'rotating', { scope: 'Read signed release manifests across production registries' }, 'Replacement reference issued.'],
    ['Backup publisher', 'Unknown', { expiry: undefined, 'rotation time': undefined }, 'Validity report is stale.'],
    ['Preview publisher', 'expired', { expiry: earlier, 'rotation time': '2026-09-12T17:43:00Z' }, 'Validity period ended.', 'Authentication blocked'],
  ]),
  cycle: group('Cycle', 'Issues · Delivery reliability', {
    'date range': 'Dec 21–27, 2026', planner: author, capacity: 18, 'time zone': 'America/New_York',
  }, [
    ['Winter maintenance', 'upcoming', {}, 'Carryover · Retry audit. Completed · Queue inventory.'],
    ['Delivery reliability and regional recovery rehearsal', 'current', { 'date range': 'Dec 14–20, 2026' }, 'Completed · Failover drill. Carryover · Retry audit.'],
    ['Support rotation', 'Unknown', { 'date range': undefined, planner: undefined, capacity: undefined }, 'Planning calendar is stale.'],
    ['Release freeze', 'past', { 'date range': 'Dec 7–13, 2026', capacity: 0 }, 'Completed · No scheduled work.', 'No carryover'],
  ]),
  decision: group('Decision', 'Issue · Delivery recovery', {
    answer: undefined, decider: operator, undo: 'Restore the previous retry policy.', 'decision time': undefined,
  }, [
    ['Should retries use jitter?', 'proposed question awaiting answer', {}, 'Fixed or randomized delay. Recommend randomized delay to spread load.'],
    ['How should delivery workers recover when the regional queue reaches its storage limit?', 'decided',
      { answer: 'Pause intake until the backlog drains.', 'decision time': earlier, undo: 'Resume intake manually.' },
      'Pause or discard. Recommended pause preserves receipts. Closure pending verification.', 'Pause selected'],
    ['Move the archive?', 'Unknown', { decider: undefined, undo: undefined }, 'Decision log is stale.'],
  ]),
  defect: group('Defect', 'Check run · Receipt replay', {
    'broken contract': 'Each receipt must be delivered once.', owner: author, 'reproduction steps': 'Disconnect after delivery, then reconnect.', 'observed version': '3.8.1',
  }, [
    ['Duplicate receipts', 'unverified', {}, 'A customer reported two identical receipts.'],
    ['Replaying a delayed batch after regional failover loses the original delivery order', 'reproduced',
      { 'broken contract': 'Receipts must retain their original order.', 'reproduction steps': 'Pause the primary, publish a batch, promote the replica and replay the batch.' },
      'Replay returned the last receipt first. Regression check compares sequence numbers.'],
    ['Missing notification', 'Unknown', { owner: undefined, 'broken contract': undefined, 'reproduction steps': undefined }, 'Reporter evidence is stale.'],
    ['Retry sends twice', 'fixed', {}, 'Replay test now returns one receipt.', 'Regression check passed'],
  ]),
  deployment: group('Deployment', 'Release · Relay 3.8.2', {
    'observed digest': previous, operator, 'desired digest': digest, 'rollout time': earlier,
  }, [
    ['Production · East', 'queued', { 'rollout time': undefined }, 'Waiting for a rollout slot.'],
    ['Production · Western regional receipt reconciliation workers', 'verified', { 'observed digest': digest }, 'Hosts reported the requested digest.', 'Artifact verified'],
    ['Staging · West', 'Unknown', { 'observed digest': undefined, operator: undefined }, 'Host report is stale.'],
    ['Production · Central', 'failed', {}, 'Health check timed out.', 'Previous digest still serving'],
  ]),
  design: group('Design', 'Component · Delivery router', {
    approach: 'Persist a receipt before acknowledging delivery.', author, constraints: 'Keep the existing wire format.', revision: 'r6',
  }, [
    ['Durable receipts', 'draft', {}, 'Reviewers read r5. Revision r6 adds a replay boundary.'],
    ['Preserve delivery order across regional failover and delayed replica promotion', 'in review', { revision: 'r7', approach: 'Commit a sequence number with each receipt and replay in ascending order.' }, 'Reviewers read r7. No later edits.'],
    ['Archive retention', 'Unknown', { approach: undefined, revision: undefined }, 'Review snapshot is stale.'],
    ['Local receipt cache', 'superseded', { revision: 'r9', approach: 'Cache receipts in memory.' }, 'Reviewers read r8. Revision r9 records the replacement.', 'Replaced by durable storage'],
  ]),
  environment: group('Environment', 'Product · Relay', {
    tier: 'Production', operator, 'live version': '3.8.2', region: 'us-east-2',
  }, [
    ['East delivery pool', 'provisioning', { 'live version': undefined }, 'Waiting for host allocation.'],
    ['Regional recovery rehearsal for the receipt reconciliation service', 'available', { tier: 'Preview · Leased slot', region: 'us-west-2' }, 'Lease granted for the rehearsal.'],
    ['Archive pool', 'Unknown', { tier: undefined, 'live version': undefined, region: undefined }, 'Inventory is stale.'],
    ['Legacy staging', 'retired', { tier: 'Staging', 'live version': undefined }, 'Traffic drained.', 'Hosts released'],
  ]),
}
