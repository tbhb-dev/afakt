import type { RecordData, Value } from '../../platforms/web/views/record-surfaces'

const recorded = '2026-12-14T14:28:00Z'
const author = 'Person · Lena Ortiz'
const reviewer = 'Person · Devon Park'
const digest = 'sha256:7d13eaf969416d110ad53b6ec06dc94d132574afa3a320a6302496f08386dcea'

type Example = {
  id: string
  title: string
  long: string
  fields: Value[]
  states: [string, string]
  check: string
  result: string
  relation: string
  evidence: string
  outcome?: Value[]
}

const examples: Record<string, Example> = {
  pr: {
    id: 'PR-718', title: 'Resume interrupted uploads',
    long: 'Resume an interrupted upload from the last verified chunk after a switch from Wi-Fi to a cellular network',
    fields: ['d47e0cb', author, 'main', '#718'],
    states: ['Draft', 'Merged'], check: 'Run the reconnect test', result: 'Merged into main as 6f0ad21.',
    relation: 'Repository · sky-route/sync', evidence: 'The push to d47e0cb invalidated earlier checks. Merge permission is checked separately.',
  },
  problem: {
    id: 'PROB-42', title: 'Duplicate chunks after reconnect',
    long: 'Uploads duplicate the final chunk when the client reconnects before the server acknowledges a checkpoint',
    fields: ['Checkpoint writes race with retries', reviewer, 'Pause sync before reconnecting', recorded],
    states: ['Investigating', 'Resolved'], check: 'Replay a delayed acknowledgement', result: 'No duplicates across 100 reconnects.',
    relation: 'Incident · Duplicate mobile uploads', evidence: 'Resolution requires 100 consecutive reconnects without duplicates.',
  },
  product: {
    id: 'PROD-21', title: 'Sky Route Sync',
    long: 'Sky Route Sync for field teams working offline across shared workstations and mobile devices',
    fields: ['Keep survey files available offline', author, 'Production · 2.8.1 / Preview · 2.9.0', 'sync-mobile'],
    states: ['Proposed', 'Retired'], check: 'Confirm catalog ownership', result: 'Users migrated to Field Kit.',
    relation: 'Component · Transfer client', evidence: 'The catalog owner proposed listing the existing mobile client.',
    outcome: ['Keep survey files available offline', author, 'No active versions', 'sync-mobile'],
  },
  release: {
    id: 'REL-291', title: '2.9.1', long: '2.9.1-rc.12+mobile.transfer-recovery.20261214.d47e0cb',
    fields: ['Public registry · Published / Public mirror · Missing', 'Agent · Release publisher', digest, recorded],
    states: ['Preparing', 'Verified'], check: 'Verify the signed manifest', result: 'Both public copies match the signed digest.',
    relation: 'Component · Transfer client', evidence: 'Retry only the missing public mirror with the original digest.',
    outcome: ['Public registry · Verified / Public mirror · Verified', 'Agent · Release publisher', digest, recorded],
  },
  repository: {
    id: 'REPO-12', title: 'sky-route/sync',
    long: 'sky-route/mobile-transfer-checkpoint-recovery-integration-tests',
    fields: ['main', author, 'Private', 'R_kgDOI8m4HQ'],
    states: ['Connected', 'Archived'], check: 'Check branch protection', result: 'Source preserved as read-only.',
    relation: 'Component · Transfer client', evidence: 'The maintainer confirmed the default branch and read access.',
  },
  request: {
    id: 'REQ-319', title: 'Share reconnect traces',
    long: 'Share redacted client and server traces for field devices that switched networks during a multipart upload',
    fields: ['Attach redacted traces to the incident', reviewer, 'General', recorded],
    states: ['Filed', 'Fulfilled'], check: 'Confirm recipient access', result: 'Redacted traces attached.',
    relation: 'Approval · Trace access', evidence: 'The recipient can share traces after removing device identifiers.',
  },
  research: {
    id: 'RES-58', title: 'Why do uploads restart?',
    long: 'Which network transitions cause the client to discard a valid checkpoint before the first retry completes?',
    fields: ['Client traces and gateway logs', reviewer, 'Checkpoint timing study', '2026-12-01 – 2026-12-12'],
    states: ['Collecting', 'Reported'], check: 'Compare gateway timestamps', result: 'Published the checkpoint timing study.',
    relation: 'No parent · Decision on retry limits', evidence: 'Traces show that the gateway accepts retries before the checkpoint write completes.',
  },
  review: {
    id: 'REV-124', title: 'Check retry safety',
    long: 'Verify that replaying a delayed acknowledgement cannot overwrite a newer checkpoint on a second device',
    fields: ['Request changes', reviewer, 'd47e0cb', null],
    states: ['Draft', 'Submitted'], check: 'Inspect the concurrency test', result: 'Changes requested on d47e0cb.',
    relation: 'PR · Resume interrupted uploads', evidence: 'Devon Park reviewed d47e0cb by Lena Ortiz. The test needs a second device.',
    outcome: ['Request changes', reviewer, 'd47e0cb', recorded],
  },
  roadmap: {
    id: 'MAP-17', title: 'Offline field work',
    long: 'Reliable offline capture, transfer recovery and cross-device reconciliation for remote survey teams',
    fields: ['Target window · First half of 2027', author, 'Offline capture → Resume → Reconcile', '2026-12-10'],
    states: ['Draft', 'Archived'], check: 'Review dependencies', result: 'Replaced by the annual plan.',
    relation: 'Product · Sky Route Sync', evidence: 'The planner moved offline capture first. Target windows are estimates.',
  },
  role: {
    id: 'ROLE-14', title: 'Release publisher',
    long: 'Regional release publisher for signed mobile transfer clients distributed through public mirrors',
    fields: ['Publish signed artifacts and retry distribution', author, 'Sky Route Sync · Public mirrors', 'r4'],
    states: ['Proposed', 'Withdrawn'], check: 'Review least privilege', result: 'Proposal withdrawn before assignment.',
    relation: 'Policy · Signed distribution', evidence: 'No effective assignments. Proposed scope covers public mirrors through 2027-03-31.',
    outcome: ['Publish signed artifacts and retry distribution', author, 'Sky Route Sync · Public mirrors', 'r9'],
  },
}

export function scenarios(key: string, view: string): [string, RecordData][] {
  const d = examples[key]
  const citation = view === 'citation'
  const base: RecordData = {
    id: d.id, title: d.title, revision: 'r4', fields: d.fields, state: d.states[0], mark: 'Routine',
    relation: d.relation, evidence: d.evidence, check: d.check, next: '2026-12-14T17:00:00Z',
    updated: '2026-12-14T15:10:00Z', allowed: !citation, href: '#' + d.id,
  }
  const rows: [string, RecordData][] = [['Typical', base]]
  if (view === 'list-row') rows.push(['Selected', { ...base, selected: true }])
  rows.push(['Long text', { ...base, title: d.long, id: d.id + '-mobile-transfer-recovery-east' }])
  rows.push(citation ? ['Missing revision', { ...base, revision: undefined }] :
    ['Missing fields', { ...base, fields: [null, null, null, null], allowed: false }])
  if (key === 'release') rows.push(['Distribution fault', {
    ...base, revision: 'r6', state: 'Publishing', mark: 'Watch', check: undefined,
    fields: ['Public registry · Published / Public mirror · Timeout', ...d.fields.slice(1)],
  }])
  rows.push(['Outcome', { ...base, revision: 'r9', state: d.states[1], mark: 'Ended',
    fields: d.outcome ?? d.fields, result: d.result, check: undefined }])
  if (!citation) rows.push(['Stale evidence', { ...base, state: 'Unknown', mark: 'Unknown',
    fields: key === 'review' ? ['Reviewed d47e0cb · Superseded', ...d.fields.slice(1)] : d.fields,
    check: undefined }])
  return rows
}
