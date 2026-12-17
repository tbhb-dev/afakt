import type { RecordData, Value } from '../../platforms/web/views/record-surfaces'

const updated = '2026-12-14T16:25:00Z'
const sample = '2026-12-14T16:00:00Z'
const owner = 'Person · Lena Ortiz'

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
  fault?: Partial<RecordData>
}

const examples = {
  issue: {
    id: 'ISS-482', title: 'Resume interrupted uploads',
    long: 'Resume interrupted uploads after a network change without sending verified chunks twice',
    fields: ['Backlog', owner, 'Needs acceptance criteria', 'I_kwDOJ8Uv754B'],
    states: ['Backlog', 'Done'], check: 'Review acceptance criteria', result: 'Reconnect tests passed.',
    outcome: ['Done', owner, 'Accepted', 'I_kwDOJ8Uv754B'],
    relation: 'Repository · Sky Route / Sync', evidence: 'A reconnect restarted the entire upload. Phases · Backlog → Refinement → Work → Closure.',
  },
  'key-result': {
    id: 'KR-38', title: 'Reduce time to resume',
    long: 'Reduce median time to resume an interrupted upload on a metered mobile connection',
    fields: ['8 s · Down from 14 s', owner, '5 s or less', sample],
    states: ['Tracking', 'Scored'], check: 'Compare mobile samples', result: 'Median fell to 5 s from 14 s.',
    outcome: ['5 s · Down from 14 s', owner, '5 s or less', sample],
    relation: 'Metric · Median resume latency', evidence: 'Mobile uploads only. Lower is better.',
  },
  memory: {
    id: 'MEM-71', title: 'Keep verified chunks on reconnect',
    long: 'Keep verified chunks until the upload owner confirms that the restored file matches its original checksum',
    fields: ['Decision · Resume protocol', owner, '30 days', sample],
    states: ['Proposed', 'Expired'], check: 'Confirm source access', result: 'Excluded from recall.',
    relation: 'Agent · Finch', evidence: 'The sponsor limited recall to the sync team.',
  },
  metric: {
    id: 'MET-64', title: 'Upload failure rate',
    long: 'Upload failure rate for resumed transfers across mobile networks in the eastern region',
    fields: ['0% · Mean over 1 h · Mobile', 'Person · Kai Wong', 'Percent', sample],
    states: ['Collecting', 'Discontinued'], check: 'Validate the next sample', result: 'Sampling stopped.',
    relation: 'Product · Sky Route', evidence: 'The collector excludes cancellations.',
    fault: { state: 'Current', fields: ['12% · Mean over 1 h · Mobile', 'Person · Kai Wong', 'Percent', sample],
      alarm: 'Mobile upload failures exceed 10%. Inspect recent deployments.' },
  },
  milestone: {
    id: 'MS-29', title: 'Offline sync preview',
    long: 'Offline sync preview for field teams working across multiple disconnected sites',
    fields: ['2027-01-22 · Originally 2027-01-15', owner, { Issues: 4 }, '2027-01-15'],
    states: ['Open', 'Closed'], check: 'Review remaining scope', result: 'Preview released.',
    outcome: ['2027-01-22 · Originally 2027-01-15', owner, { Issues: 0 }, '2027-01-15'],
    relation: 'Release · Winter preview', evidence: 'The planner extended device testing by one week.',
  },
  objective: {
    id: 'OBJ-18', title: 'Make offline work reliable',
    long: 'Keep field teams productive when they switch networks during large uploads and background synchronization',
    fields: ['99% successful resumes · Baseline 94%', owner, 'Q4 2026', '2026-10-01'],
    states: ['Draft', 'Scored'], check: 'Confirm the baseline', result: 'Q4 success rose from 94% to 99%.',
    relation: 'Key result · Successful resumes', evidence: 'The baseline covers mobile transfers at the start of Q4.',
  },
  'park-record': {
    id: 'PARK-52', title: 'Publish release notes',
    long: 'Publish localized release notes to the customer portal after the final regional deployment completes',
    fields: ['release.published:west:812', 'Person · Sam Bell', 'Portal returned 503', sample],
    states: ['Parked', 'Delivered'], check: 'Verify portal recovery', result: 'Delivered once with the original event key.',
    relation: 'Workflow · Release publication', evidence: 'Only the portal delivery failed. Retry that rule with the original event key.',
  },
  person: {
    id: 'P-84', title: 'Lena Ortiz', long: 'María Alejandra Fernández de la Torre Rodríguez',
    fields: ['Planner', 'Delivery', 'Sky Route', 'directory:88431'],
    states: ['Invited', 'Deactivated'], check: 'Confirm invitation acceptance', result: 'Access removed. Past approvals retain attribution.',
    relation: 'Role · Release planner', evidence: 'The team requested access to release planning.',
  },
  plan: {
    id: 'PL-42', title: 'Launch resumable transfers',
    long: 'Launch resumable transfers across desktop and mobile clients after validating mixed client versions',
    fields: [{ Complete: 0, Waiting: 3 }, owner, '2026-12-15T18:00:00Z', 'I_kwDOJ8Uv754C'],
    states: ['Waiting', 'Done'], check: 'Confirm runner capacity', result: 'All direct members completed.',
    outcome: [{ Complete: 3, Waiting: 0 }, owner, '2026-12-15T18:00:00Z', 'I_kwDOJ8Uv754C'],
    relation: 'Issue · Resume interrupted uploads', evidence: 'Admission freezes the direct members and execution together.',
    fault: { state: 'Startup fault', mark: 'Ended', result: 'No runner available before the deadline. Reopen for a new execution.',
      updated: '2026-12-15T18:01:00Z' },
  },
  policy: {
    id: 'POL-26', title: 'Production release approval',
    long: 'Require independent approval for production releases that change the upload manifest or recovery protocol',
    fields: ['Ask · Obtain release owner approval before deployment', 'Person · Sam Bell', 'Target is production', 'r4'],
    states: ['Draft', 'Superseded'], check: 'Review approval scope', result: 'Replaced by revision r10.',
    outcome: ['Ask · Obtain release owner approval before deployment', 'Person · Sam Bell', 'Target is production', 'r9'],
    relation: 'Workflow · Production release', evidence: 'The rule applies to production deployments only.',
  },
} satisfies Record<string, Example>

export type ObjectKey = keyof typeof examples

export function scenarios(key: ObjectKey, view: string): [string, RecordData][] {
  const d: Example = examples[key]
  const citation = view === 'citation'
  const base: RecordData = {
    title: d.title, id: d.id, revision: 'r4', state: d.states[0], mark: 'Routine',
    fields: d.fields, relation: d.relation, evidence: d.evidence, updated,
    check: d.check, next: '2026-12-14T17:00:00Z', allowed: !citation, href: '#' + d.id,
  }
  const rows: [string, RecordData][] = [['Typical', base]]
  if (view === 'list-row') rows.push(['Selected', { ...base, selected: true }])
  rows.push(['Long text', { ...base, title: d.long, id: d.id + '-east-production-mobile-transfer-recovery' }])
  rows.push(citation ? ['Missing revision', { ...base, revision: undefined }] :
    ['Missing fields', { ...base, fields: [null, null, null, null], allowed: false }])
  if (d.fault) rows.push([d.fault.alarm ? 'Active alarm' : 'Startup fault', { ...base, check: undefined, ...d.fault }])
  rows.push(['Outcome', { ...base, revision: 'r9', state: d.states[1], mark: 'Ended',
    fields: d.outcome ?? d.fields, result: d.result, check: undefined }])
  if (!citation) rows.push(['Stale evidence', { ...base, state: 'Unknown', mark: 'Unknown', check: undefined }])
  return rows
}
