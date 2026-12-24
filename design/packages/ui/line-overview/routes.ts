// Group phases by the decision visible to the reader. Order also sets keyboard order.
export type Route = {
  stops: Record<string, string>
  edges: [from: string, to: string, condition: string, action: string][]
}
export type Workflow = 'issue' | 'pr' | 'build' | 'plan' | 'incident' | 'change'
export const routes = {
  issue: {
    stops: {
      Backlog: 'wake read wait', Refinement: 'gate', Work: 'start author adopt_run pr report_pr_end returned result rework',
      Closure: 'closure review recheck checked close verify', Closed: 'done observed', Hold: 'hold',
    },
    edges: [
      ['Backlog','Refinement','Ready','ReadIssue'],
      ['Refinement','Work','Admit','Reserve'],
      ['Work','Closure','Merged','Consume'],
      ['Closure','Closed','Verified','Verify'],
      ['Refinement','Hold','If denied','Deny'],
      ['Work','Hold','If spent','Exhaust'],
      ['Work','Backlog','↩ Attempt 2','Retry'],
      ['Closure','Work','↩ Findings · 2','Check'],
      ['Closure','Hold','If denied','Deny'],
      ['Backlog','Closed','If already closed','ReadIssue'],
    ],
  },
  pr: {
    stops: {
      Ready: 'intake ready eligible', Review: 'review verdict', Fix: 'fix', Merge: 'merge queued',
      Hold: 'exhausted timeout hold unread', Done: 'sending finalizing done',
    },
    edges: [
      ['Ready','Review','Eligible','Review'],
      ['Review','Merge','Go','Go'],
      ['Merge','Done','Merged','Observe'],
      ['Review','Fix','Blocked','Block'],
      ['Fix','Ready','↩ Push · 2','Push'],
      ['Merge','Ready','↩ Refused · 2','Refuse'],
      ['Review','Hold','Third block','Escalate'],
      ['Merge','Hold','If timeout','Timeout'],
      ['Hold','Done','If verified','Observe'],
    ],
  },
  build: {
    stops: { Launch: 'start', Author: 'author', 'Pull request': 'adopt_run pr', Report: 'report_pr_end returned', Result: 'result' },
    edges: [
      ['Launch','Author','Started','Launch'],
      ['Author','Pull request','Opened','OpenPR'],
      ['Pull request','Report','PR ended','EndPR'],
      ['Author','Report','If no PR','AuthorFailure'],
      ['Report','Result','Return','FinishBuild'],
    ],
  },
  plan: {
    stops: { Read: 'Start', Validate: 'Partial', Monitor: 'Active', Stalled: 'ActiveWithFault', Complete: 'Done', Expired: 'StartupFault' },
    edges: [
      ['Read','Validate','Page one','ReadPage'],
      ['Validate','Read','↩ Read · 2','ReadError'],
      ['Validate','Monitor','Pins set','P1'],
      ['Monitor','Complete','All closed','P2'],
      ['Monitor','Stalled','If overdue','PlanFault'],
      ['Stalled','Complete','Reconciled','P2'],
      ['Read','Expired','If timeout','StartupFault'],
      ['Validate','Expired','If timeout','StartupFault'],
    ],
  },
  incident: {
    stops: { Intake: 'Report Claim', Triage: 'Route', Response: 'Apply ReadBack', Evidence: 'Observe Collect', Closed: 'Close' },
    edges: [
      ['Intake','Triage','Claimed','Claim'],
      ['Triage','Response','Granted','Route'],
      ['Response','Triage','↩ Retry · 2','ReadBack'],
      ['Response','Evidence','Confirmed','ReadBack'],
      ['Evidence','Closed','Quiet 12 h','Close'],
    ],
  },
  change: {
    stops: { Intake: 'queued read', Approval: 'policy wait hold ready', Pull: 'pull', Verify: 'verify passed', Recovery: 'rollback', Transfer: 'transfer', Result: 'end' },
    edges: [
      ['Intake','Approval','Dry run','Plan'],
      ['Approval','Intake','↩ Edit · 2','Edit'],
      ['Approval','Pull','Merged','Observe'],
      ['Pull','Verify','Receipts','Verify'],
      ['Verify','Result','Passed','Pass'],
      ['Pull','Recovery','If failed','Recover'],
      ['Verify','Recovery','If failed','Recover'],
      ['Recovery','Result','Restored','Confirm'],
      ['Intake','Transfer','If non-pull','Transfer'],
      ['Transfer','Result','Accepted','Confirm'],
      ['Approval','Result','If denied','Resolve'],
    ],
  },
} satisfies Record<Workflow, Route>
