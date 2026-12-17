import type { Evidence } from '../../platforms/web/views/object-view'

const updated = '2026-12-14T14:20Z'
const nextCheck = '2026-12-14T14:25Z'
const parts = ['Transfer client · PR 284', 'Signature tests · PR 285']
const records = {
  "account": {
    "kind": "Account",
    "id": "ACCOUNT-813",
    "title": "flightlab-ci",
    "longTitle": "flightlab-production-artifact-signing-north-america-secondary",
    "values": {
      "quota": "68% remaining",
      "custodian": "Person · Maya Chen",
      "provider": "GitHub",
      "last use": "2026-12-14T14:17Z"
    },
    "state": "enabled",
    "end": "closed",
    "result": "Access revoked",
    "relation": "Run R-813 · Publish web bundle",
    "history": "Quota refreshed"
  },
  "agent": {
    "kind": "Agent",
    "id": "AGENT-814",
    "title": "Harbor",
    "longTitle": "Harbor · Release verification for signed macOS and Linux archives",
    "values": {
      "delegated scope": "Read build logs",
      "sponsor": "Person · Noor Patel",
      "model": "GPT-6.3 Astra",
      "profile revision": "v12"
    },
    "state": "available",
    "end": "retired",
    "result": "Delegation ended",
    "relation": "Executing account · flightlab-ci",
    "history": "Sponsor verified"
  },
  "alarm": {
    "kind": "Alarm",
    "id": "ALARM-815",
    "title": "Signing queue stalled",
    "longTitle": "No signing capacity remains for the production macOS release queue after failover",
    "values": {
      "priority": "P2 Medium",
      "responder": "Person · Maya Chen",
      "time left": "12 min",
      "onset time": "2026-12-14T14:10Z"
    },
    "state": "active, unacknowledged",
    "end": "Returned to normal, unacknowledged",
    "result": "Queue draining",
    "relation": "Host · signer-west",
    "history": "Heartbeat missed"
  },
  "approval": {
    "kind": "Approval",
    "id": "APPROVAL-816",
    "title": "Publish signed archive",
    "longTitle": "Publish signed desktop archives and their checksums to the production update channel",
    "values": {
      "target": "Sky Route · macOS",
      "approver": "Person · Noor Patel",
      "digest": "sha256:32e40fb15c03",
      "expiry": "2026-12-14T15:00Z"
    },
    "state": "requested",
    "end": "approved",
    "result": "Digest authorized",
    "relation": "Agent · Harbor · Release scope",
    "history": "Digest checked"
  },
  "audit-event": {
    "kind": "Audit event",
    "id": "AUDIT-EVENT-817",
    "title": "Read signing policy",
    "longTitle": "Requested temporary access to the production artifact signing policy from the release workspace",
    "values": {
      "target": "Policy · Release signing",
      "principal": "Agent · Harbor",
      "outcome": "Allowed",
      "event time": "2026-12-14T14:16Z"
    },
    "state": "recording",
    "end": "recorded",
    "result": "Denied",
    "relation": "Account · flightlab-ci",
    "history": "Receipt received"
  },
  "brief": {
    "kind": "Brief",
    "id": "BRIEF-818",
    "title": "Verify signed downloads",
    "longTitle": "Verify signed downloads after interrupting and resuming a transfer across release mirrors",
    "values": {
      "required output": "Checksum report",
      "issuer": "Person · Noor Patel",
      "run profile": "Read only",
      "input digest": "sha256:531fdc61054e"
    },
    "state": "draft",
    "end": "superseded",
    "result": "Replaced by revision 5",
    "relation": "Run R-813 · Signature verification",
    "history": "Inputs captured"
  },
  "build": {
    "kind": "Build",
    "id": "BUILD-819",
    "title": "fix/resume-download",
    "longTitle": "fix/resume-interrupted-downloads-after-production-mirror-failover-without-dropping-signatures",
    "values": {
      "build key": "BLD-813",
      "author agent": "Agent · Harbor",
      "part count": 2,
      "attempt number": 1
    },
    "state": "authoring",
    "end": "merged",
    "result": "Both parts merged",
    "relation": "Issue SG-279 · Resume downloads",
    "history": "Branch created"
  },
  "change": {
    "kind": "Change",
    "id": "CHANGE-820",
    "title": "Rotate signing key",
    "longTitle": "Rotate the production signing key across both release mirrors without interrupting existing downloads",
    "values": {
      "risk class": "Normal approval",
      "approver": "Person · Maya Chen",
      "rollback plan": "Restore key v7",
      "dry run digest": "sha256:71bc809334de"
    },
    "state": "filed",
    "end": "verified",
    "result": "Signature valid",
    "relation": "Production · 98ac120 matches merged revision",
    "history": "Dry run passed"
  },
  "check-run": {
    "kind": "Check run",
    "id": "CHECK-RUN-821",
    "title": "Signature verification",
    "longTitle": "Verify signatures for resumed downloads across all supported desktop architectures",
    "values": {
      "conclusion": "Pending",
      "provider": "GitHub Actions",
      "head revision": "98ac120",
      "attempt number": 2
    },
    "state": "queued",
    "end": "completed",
    "result": "Failed",
    "relation": "PR 284 · Resume downloads",
    "history": "Attempt 1 timed out"
  },
  "chore": {
    "kind": "Chore",
    "id": "CHORE-822",
    "title": "Refresh signing fixtures",
    "longTitle": "Refresh signing fixtures for the release mirror and the offline recovery test suite",
    "values": {
      "maintenance scope": "Release tests",
      "owner": "Person · Maya Chen",
      "invariant": "Reject unsigned bundles",
      "base revision": "98ac120"
    },
    "state": "planned",
    "end": "verified",
    "result": "Unsigned bundle rejected",
    "relation": "Check · Signature verification",
    "history": "Baseline captured"
  }
}

export type ObjectKey = keyof typeof records

export function examples(key: ObjectKey): Evidence[] {
  const { longTitle, end, result, ...source } = records[key]
  const alarm = key === 'alarm'
  const typical: Evidence = {
    ...source, updated, revision: 4,
    nextCheck: alarm ? undefined : nextCheck,
    mark: alarm ? 'Alarm' : key === 'approval' ? 'Decision' : 'Routine',
    parts: key === 'build' ? parts : undefined,
    consequence: alarm ? 'Production macOS downloads will miss the release window.' : undefined,
  }
  const long = {
    ...typical, title: longTitle, id: source.id + '-production-us-west-release-mirror-secondary',
    values: alarm ? {...source.values, priority: 'P1 High', 'time left': '3 min'} : source.values,
  }
  const missing: Evidence = {
    ...typical, id: source.id + '-B', revision: undefined, state: 'Unknown', mark: 'Unknown',
    values: {}, nextCheck: undefined, relation: 'Not recorded', history: 'Last update is stale',
    parts: undefined, consequence: undefined,
  }
  const finished: Evidence = {
    ...typical, id: source.id + '-C', state: end, result, revision: 5,
    mark: alarm ? 'Watch' : 'Ended', nextCheck: undefined, consequence: undefined,
    values: {...source.values},
  }
  if (alarm) finished.values['time left'] = 'Recovered'
  if (key === 'check-run') finished.values.conclusion = result
  if (key === 'audit-event') finished.values.outcome = result
  return [typical, long, missing, finished]
}
