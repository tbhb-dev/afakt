type State = 'Routine' | 'Watch' | 'Unknown' | 'Decision' | 'Alarm' | 'Ended'
function view(record: string, actor: string, title: string, state: State, status: string,
  fields: Record<string, string | number>, actions: Record<string, string> = {}, blocked?: string) {
  return { record, actor, title, state, status, fields, actions, blocked }
}
export type Flow = Record<string, ReturnType<typeof view>>
const ada = 'Ada Chen'
const board = 'Planning / Cycle 24'
const question = 'Intent / Session 73 / Reconnect'
const rule = 'Restore the previous board only after checking membership.'
const access = 'Platform / Accounts / Mina Park'
const grant = { Scope: 'Sky Route · staging only', Add: 'Read deployment logs', Remove: 'Start deployments', Retain: 'View releases' }
const prod = 'Products / Board API / Production'
const target = { Requested: 'sha256:cf81…bb04', 'East targets': 8, East: 'sha256:cf81…bb04', 'West targets': 4 }
const seen = { ...target, West: target.Requested, 'East observed': '2026-12-14T14:26Z', 'West observed': '2026-12-14T14:27Z' }
const cost = 'Insights / Compute / Studio'
const weeks = { 'Nov 30 – Dec 6': '22% · $220', 'Dec 7 – 13': '30% · $300', Allowance: '$1,000 each week' }
const models = { ...weeks, 'Atlas · build': '12% → 22% (+10 points)', 'Swift · review': '10% → 8% (−2 points)' }

export const queue = {
  Queue: view('Factory / Merge queue', 'Merge controller', 'Oldest first', 'Watch', 'Delayed',
    { 'PR 418': 'Board reconnect · waiting 18 min', 'PR 421': 'Search index · waiting 6 min' }, { 'Open PR 418': 'Check' }),
  Check: view('Factory / PR 418 / 9c8d12a', 'Runner west', 'Board reconnect', 'Watch', 'Failed',
    { 'Browser test': 'Expected board 17, received board 1.', Attempt: 'Run 812 · fixture store timed out' }, { 'Inspect retry': 'Pending' }),
  Pending: view('Factory / PR 418 / 9c8d12a', 'Runner west', 'Browser test', 'Routine', 'Retry pending',
    { 'Run 813': 'Restoring the fixture store', Queue: 'Held behind required check' }, { 'Refresh result': 'Passed' }, 'Merge'),
  Passed: view('Factory / PR 418 / 9c8d12a', 'Merge controller', 'Board reconnect merged', 'Ended', 'Passed',
    { 'Run 813': 'Board 17 restored · 9c8d12a', 'Queue exit': '2026-12-14T14:12Z', 'Next item': 'PR 421' }),
}

export const session = {
  Question: view(question, 'Planner', 'Which board should reopen?', 'Decision', 'Unresolved',
    { Context: 'A returning member may have lost access while offline.', Draft: 'Restore the last board.' }, { 'Open access policy': 'Context' }),
  Context: view(question, ada, 'Workspace access policy', 'Unknown', 'Detail missing',
    { Membership: 'Check access again on reconnect.', Planner: 'Which destination is safe if access changed?' }, { 'Save draft': 'Draft' }, 'Send'),
  Draft: view(question, ada, 'Which board should reopen?', 'Routine', 'Draft saved',
    { Draft: 'Restore the last board.', 'Policy update': 'Use the workspace default when membership expires.' }, { 'Resume with fallback': 'Answer' }),
  Answer: view(question, ada, 'Reply to Planner', 'Decision', 'Ready',
    { Answer: 'Restore the last board if still authorized. Otherwise open the workspace default.' }, { 'Send answer': 'Reply' }),
  Reply: view(question, 'Planner', 'Reconnect behavior', 'Ended', 'Resolved',
    { Reply: 'I’ll check membership before restoring the last board and test that revoked access opens the workspace default.' }),
}

export const citation = {
  Standard: view('Knowledge / Client standard / §4', 'Client team', 'Restoring a session', 'Routine', 'Release 3.2',
    { 'Paragraph 4.2': rule, Citation: 'Board access · revision 1' }, { 'Follow citation': 'Decision' }),
  Decision: view('Knowledge / Board access / Revision 1', 'Security team', 'Check cached access', 'Watch', 'Superseded',
    { Scope: 'Clients before 3.2', Replacement: 'Revision 2 · online membership' }, { 'Open revision 2': 'Unavailable' }),
  Unavailable: view('Knowledge / Board access / Revision 2', 'Security team', 'Access unavailable', 'Unknown', 'Authority unknown',
    { 'Cited answer': rule, Access: 'Document service unavailable. Keep this passage open.' }, { 'Retry replacement': 'Replacement' }, 'Use rule'),
  Replacement: view('Knowledge / Board access / Revision 2', 'Security team', 'Check online membership', 'Routine', 'Current',
    { Scope: 'Web clients from 3.2 onward', 'Supporting passage': 'Fetch current membership before restoring any saved board.' }, { 'Return to paragraph': 'Return' }),
  Return: view('Knowledge / Client standard / §4', 'Client team', 'Restoring a session', 'Ended', 'Verified',
    { 'Paragraph 4.2': rule, Authority: 'Board access · revision 2 · applies to web 3.2' }),
}

export const cycle = {
  Board: view(board, ada, 'Cycle board', 'Watch', 'Blocked',
    { Blocked: 'SG-192 · Restore board', 'In progress': 'SG-180 · Membership endpoint', Done: 'SG-171 · Save board ID' }, { 'Open SG-192': 'Dependency' }),
  Dependency: view(board + ' / SG-192', ada, 'Restore board', 'Watch', 'Waiting',
    { Dependency: 'SG-180 · Membership endpoint in review', Acceptance: 'Restore authorized boards only.' }, { 'Refresh SG-180': 'Closed' }, 'Move to Done'),
  Closed: view(board + ' / SG-180', 'Luis Ortiz', 'Membership endpoint', 'Ended', 'Closed',
    { Verification: 'Revoked members receive a denial.', Unblocks: 'SG-192' }, { 'Reopen SG-192': 'Ready' }),
  Ready: view(board + ' / SG-192', ada, 'Restore board', 'Decision', 'Ready',
    { Blockers: 0, 'Authorized member': 'Previous board restored', 'Revoked member': 'Default board opened' }, { 'Move to Done': 'Done' }),
  Done: view(board, ada, 'Cycle board', 'Ended', 'Done',
    { Blocked: 0, 'In progress': 0, Done: 'SG-192 · Restore board · SG-180 · Membership endpoint · SG-171 · Save board ID' }),
}

export const role = {
  Account: view(access, ada, 'Mina Park', 'Routine', 'Deployer',
    { Team: 'Sky Route', Requested: 'Support reader · staging' }, { 'Preview role': 'Preview' }),
  Preview: view(access, ada, 'Deployer → Support reader', 'Decision', 'Preview', grant, { 'Request approval': 'Pending' }),
  Pending: view(access, ada, 'Access request 52', 'Watch', 'Pending', grant, { 'Check decision': 'Approved' }, 'Apply role'),
  Approved: view(access, 'Luis Ortiz', 'Access request 52', 'Ended', 'Approved', { Role: 'Support reader', Scope: grant.Scope }, { 'Reopen preview': 'Review' }),
  Review: view(access, ada, 'Approved scope unchanged', 'Decision', 'Ready', grant, { 'Apply role': 'Effective' }),
  Effective: view(access, ada, 'Effective access', 'Ended', 'Matches preview',
    { Scope: grant.Scope, Allowed: 'Read deployment logs · View releases', Denied: 'Start deployments', Production: 'Unchanged' }),
}

export const rollout = {
  Product: view('Products / Sky Route', 'Support', 'Component releases', 'Routine', 'Published', { 'Board API': '3.2.1', Client: '3.2.0' }, { 'Open Board API': 'Release' }),
  Release: view('Products / Board API / 3.2.1', 'Publisher', 'Board API release', 'Ended', 'Published', { Digest: target.Requested }, { 'View environments': 'Environments' }),
  Environments: view('Products / Board API', 'Support', 'Environments', 'Routine', '3.2.1', { Staging: 'Verified', Production: 'Coverage incomplete' }, { 'Select production': 'Expired' }),
  Expired: view(prod, 'Support', 'West group', 'Unknown', 'Expired',
    { ...target, 'West last seen': '2026-12-14T13:40Z', West: 'sha256:aa20…cdf2 · stale' }, { 'Refresh west': 'Fresh', 'Record unknown': 'Unknown' }, 'Confirm match'),
  Unknown: view(prod, 'Support', 'Support findings', 'Unknown', 'Unconfirmed',
    { ...target, 'West last seen': '2026-12-14T13:40Z', 'Missing targets': 4 }, { 'Resume west': 'Fresh' }),
  Fresh: view(prod, 'Support', 'West group', 'Routine', 'Complete', seen, { 'Record match': 'Findings' }),
  Findings: view(prod, 'Support', 'Support findings', 'Ended', 'Confirmed', { ...seen, 'Matching targets': 12 }),
}

export const usage = {
  Explore: view(cost, ada, 'Weekly allowance', 'Unknown', 'Incomplete',
    { 'Nov 30 – Dec 6': '$1,000 allowance · complete', 'Dec 7 – 13': '$1,000 allowance · Dec 9 missing' }, { 'Save fixed dates': 'Saved' }, 'Compare'),
  Saved: view(cost, ada, 'Saved comparison', 'Watch', 'Waiting for charges',
    { Window: 'Nov 30 – Dec 13 · fixed', Gap: 'Dec 9 import pending' }, { 'Reopen after import': 'Coverage' }),
  Coverage: view(cost, ada, 'Weekly allowance', 'Routine', 'Both weeks complete', weeks, { 'Group by model': 'Models' }),
  Models: view(cost, ada, 'Usage by model', 'Routine', '+8 points', models, { 'Inspect charges': 'Charges' }),
  Charges: view(cost, ada, 'Charges by role', 'Unknown', 'Run link missing',
    { 'Earlier · $220': 'Build B71 $120 · Review R71 $100', 'Later · $300': 'Build B72 $220 · Review R72 $80', 'Duplicate charges': 0, B72: 'No run link' }, { 'Record gap': 'Gap' }, 'Publish unit cost'),
  Gap: view(cost, ada, 'Reconciled charges', 'Watch', 'Unit cost withheld', { ...weeks, Gap: 'B72 · missing run attribution' }, { 'Save report': 'Report' }),
  Report: view(cost, ada, 'Weekly usage report', 'Ended', 'Saved', { ...models, Decision: 'Review Atlas runs before changing the allowance. Unit cost withheld until B72 has a run link.' }),
}

const goal = 'Bring me back to my board after a reconnect.'
const scope = { Initiative: 'Keep teams in context', Epic: 'Session continuity', 'Feature SG-192': 'Restore authorized boards. Open the default after access changes.' }
const plan = 'Planning / Plan 37 / SG-192'
const pr = 'Factory / SG-192 / PR 418'
const release = 'Products / Client 3.2.1'
const change = 'Platform / Production / Change 64'
const digest = 'sha256:bd91…f9c1'
const live = { Intended: digest, Observed: '3.2.0 · sha256:cc51…ab10' }

export const delivery = {
  Session: view('Intent / Session 73 / Turn 9', ada, 'Reconnect behavior', 'Routine', 'Open', { Request: goal }, { 'Inspect proposal': 'Proposal' }),
  Proposal: view('Intent / Session 73 / Turn 9', 'Planner', 'Plan 37', 'Decision', 'Scope review', { 'Ada Chen · turn 9': goal, Proposal: 'Restore the previous board after checking access.' }, { 'Review members': 'Scope' }),
  Scope: view(plan, ada, 'Session continuity', 'Decision', 'Draft', { ...scope, Members: 'Epic only' }, { 'Admit plan': 'Fault' }),
  Fault: view(plan, 'Scheduler', 'Startup fault', 'Watch', 'Missing member', { Missing: 'SG-192 belongs to the epic but is outside the frozen set.', Runs: 0 }, { 'Return to scope': 'Members' }),
  Members: view(plan, ada, 'Include SG-192', 'Decision', 'Complete', { ...scope, Members: 'Epic and feature · no separate task needed' }, { 'Freeze and admit': 'Refinement' }),
  Refinement: view('Factory / SG-192 / Run 812', 'Builder', 'Refinement complete', 'Routine', 'Eligible', { Source: 'Plan 37 · SG-192', Tests: 'Restore board 17 and deny revoked access.', Build: 'Client 3.2.1 · PR 418' }, { 'Open PR 418': 'Push' }),
  Push: view(pr, 'Builder', 'New push', 'Watch', 'Evidence stale', { Head: '9c8d12a', 'Checks and review': 'Passed on 72ab931 only' }, { 'Refresh evidence': 'Verified' }, 'Close feature'),
  Verified: view(pr, 'Luis Ortiz', 'Acceptance tests', 'Ended', 'Approved', { Head: '9c8d12a', Review: 'Approved · 9c8d12a', 'Checks · 9c8d12a': 'Board 17 restored · revoked access opens default', Closure: 'SG-192 closed by PR 418' }, { 'Inspect release': 'Partial' }),
  Partial: view(release, 'Publisher', 'Publication receipts', 'Watch', 'Partial', { Origin: digest, Edge: 'Upload timed out' }, { 'Retry edge': 'Published' }),
  Published: view(release, 'Publisher', 'Publication receipts', 'Ended', 'Published', { Origin: digest, Edge: digest }, { 'Open Change 64': 'Approval' }),
  Approval: view(change, ada, 'Client 3.2.1', 'Decision', 'Approval pending', live, { 'Check approval': 'Approved' }, 'Deploy'),
  Approved: view(change, 'Luis Ortiz', 'Production approval', 'Routine', 'Approved', live, { 'Deploy and verify': 'Deployment' }),
  Deployment: view(change, 'Deployment controller', 'Production deployment', 'Ended', 'Verified', { Intended: digest, Observed: digest }, { 'Check live client': 'Cached' }),
  Cached: view(release, 'Edge probe', 'Reconnect test', 'Watch', 'Old client', { Live: '3.2.0 · default board opened', Expected: '3.2.1 · board 17' }, { 'Repeat live test': 'Live' }),
  Live: view(release, 'Edge probe', 'Reconnect test', 'Ended', 'Live', { Live: digest, Member: 'Board 17 restored', Revoked: 'Default board opened' }, { 'Trace SG-192': 'Source' }),
  Source: view('Planning / SG-192', ada, 'Delivery evidence', 'Ended', 'Matched', { 'Client 3.2.1': digest, Closure: 'PR 418 · 9c8d12a', 'Session 73 · turn 9': goal }),
}

const alarm = 'Factory / Alarm 36 / runner-west'
const host = 'Platform / Hosts / runner-west'
const incident = 'Factory / Incident 91 / runner-west'
const pinned = { 'Alarm 36': 'Queue starvation · runner-west' }
const restored = '2026-12-14T15:08Z'
export const recovery = {
  Active: view(alarm, 'Queue detector', 'Queue starvation', 'Alarm', 'Active', { Priority: 'High', Consequence: 'Release jobs will miss their deadline.', Scope: 'West release queue', Remaining: '8 min', Acknowledge: 'Record recognition and stop repeat notifications.' }, { Acknowledge: 'Acknowledged', 'Inspect before recognition': 'Unrecognized' }),
  Unrecognized: view(host, 'Independent probe', 'Queue drained before recognition', 'Watch', 'Recognition pending', { ...pinned, Recovered: restored, Condition: 'Normal · recognition still required' }, { Acknowledge: 'Recognized' }),
  Recognized: view(alarm, ada, 'Alarm history', 'Ended', 'Acknowledged', { Recovered: restored, Recognition: '2026-12-14T15:09Z' }),
  Acknowledged: view(alarm, ada, 'Queue starvation', 'Alarm', 'Still active', { Recognition: '2026-12-14T15:02Z', Notifications: 'Repeat notifications stopped' }, { 'Open runner-west': 'Stale' }),
  Stale: view(host, 'Host monitor', 'Worker capacity', 'Unknown', 'Stale sample', { ...pinned, Sample: '2026-12-14T14:40Z', 'Change 65 approved': '2026-12-14T14:58Z', Deployment: '2026-12-14T15:00Z' }, { 'Query queue probe': 'Probe' }, 'Request mitigation'),
  Probe: view(host, 'Queue probe', 'No jobs claimed', 'Watch', 'Confirmed', { ...pinned, Sample: '2026-12-14T15:03Z', 'Waiting jobs': 18, 'Available workers': 0 }, { 'Open Incident 91': 'Incident' }),
  Incident: view(incident, ada, 'Queue starvation', 'Watch', 'Cause open', { ...pinned, 'Last good': 'sha256:a67c…d401', 'First failure': 'sha256:b010…c332 · Change 65', Timing: 'Claims stopped after deployment. Timing alone cannot establish cause.' }, { 'Inspect PR 422': 'Review' }),
  Review: view('Factory / PR 422', 'Luis Ortiz', 'Reduce idle capacity', 'Routine', 'Reviewed', { ...pinned, Review: 'Approved worker scale-down citing the capacity floor decision.' }, { 'Read decision': 'Decision' }),
  Decision: view('Knowledge / Capacity floor', 'Operations team', 'Reserve one release worker', 'Unknown', 'Proof missing', { ...pinned, Policy: 'Keep a worker available while jobs wait.', Evidence: 'No scheduler trace for the first failure.' }, { 'Open Problem 28': 'Problem' }),
  Problem: view(incident, ada, 'Problem 28', 'Unknown', 'Cause open', { ...pinned, Evidence: 'Queue probe confirms starvation. Replay needed to test scale-down.', Runbook: 'Restore the last healthy worker image with duty lead approval.' }, { 'Open runbook': 'Runbook' }),
  Runbook: view(host, 'Duty lead · Luis Ortiz', 'Restore worker image', 'Decision', 'Approved', { ...pinned, Image: 'sha256:a67c…d401', Request: 'Rollback 66 · west only' }, { 'Request rollback': 'Uncertain' }),
  Uncertain: view(host, ada, 'Rollback 66', 'Unknown', 'Reply timed out', { ...pinned, Request: 'Submission status unknown. Check receipt 66.' }, { 'Look up receipt 66': 'Receipt' }, 'Retry rollback'),
  Receipt: view(host, 'Deployment controller', 'Rollback 66', 'Routine', 'Applied', { ...pinned, Image: 'sha256:a67c…d401', Applied: '2026-12-14T15:06Z' }, { 'Verify recovery': 'Quiet' }),
  Quiet: view(incident, ada, 'Recovery observations', 'Watch', 'Quiet interval', { ...pinned, 'Queue probe': 'No waiting jobs', 'Release canary': 'Job completed', Recovered: restored, Required: '10 min without recurrence' }, { 'Check interval': 'Regression' }, 'Close incident'),
  Regression: view(incident, ada, 'Closure checks', 'Decision', 'Quiet for 10 min', { ...pinned, 'Problem 28': 'Replay confirms scale-down during a pending claim.', Detector: 'Queue starvation · healthy', 'Fault node': 'runner-west · worker floor', Runbook: 'Restore worker image · receipt 66', Regression: 'Pending claim retains one worker · passed' }, { 'Close and view history': 'History' }),
  History: view(alarm, ada, 'Alarm history', 'Ended', 'Recovered', { Acknowledged: '2026-12-14T15:02Z', Recovered: restored, 'Incident 91 closed': '2026-12-14T15:18Z' }),
}

const metric = 'Insights / Repeat faults'
const segment = { Segment: 'Web · release builds · west', Unit: 'Runs with a repeated fault per 100 runs' }
const baseline = { ...segment, 'Dec 12': '12% · 12 of 100 runs' }
const experiment = 'Planning / Improvement 17'
export const trend = {
  Baseline: view(metric, ada, 'Daily repeat rate', 'Routine', 'Dec 12', baseline, { 'Save baseline': 'Saved' }),
  Saved: view(metric, ada, 'Baseline 25', 'Ended', 'Saved', baseline, { 'Open contributing runs': 'Missing' }),
  Missing: view('Factory / Baseline 25', 'Build monitor', 'Attempt comparison', 'Unknown', 'Missing evidence', { 'Run 807': 'Cache timeout · restore · both attempts', 'Run 808': 'Attempt log unavailable' }, { 'Mark gap and return': 'Gap' }),
  Gap: view(metric, ada, 'Baseline 25', 'Unknown', 'Gap recorded', { ...baseline, Gap: 'Run 808 · restore log missing' }, { 'Reopen imported logs': 'Runs' }),
  Runs: view('Factory / Baseline 25', 'Build monitor', 'Repeated cache timeouts', 'Routine', 'Complete', { 'Run 807': 'Restore · timeout → timeout', 'Run 808': 'Restore · timeout → timeout', 'Matching runs': 12 }, { 'Nominate improvement': 'Proposal' }),
  Proposal: view(experiment, ada, 'Stagger cache requests', 'Decision', 'Review requested', { Baseline: '25 · 12%', Prediction: 'At most 6% after one day', Change: 'Add jitter to cache restore only.' }, { 'Request independent review': 'Review' }),
  Review: view('Factory / PR 427', 'Luis Ortiz', 'Independent review', 'Ended', 'Approved', { Source: 'Improvement 17 · Ada Chen', Diff: 'Restore jitter only', Policy: 'Retry limit unchanged' }, { 'Check adoption': 'Adoption' }),
  Adoption: view('Platform / West / Change 71', 'Deployment controller', 'Release workers', 'Ended', 'Adopted', { Source: 'PR 427 · all west workers', Applied: '2026-12-13T00:00Z' }, { 'Compare next day': 'Result', 'Inspect rising rate': 'Worse' }),
  Result: view(metric, ada, 'Improvement 17', 'Routine', 'Prediction met', { ...baseline, 'Dec 13': '5% · 5 of 100 runs', Prediction: 'At most 6%' }, { 'Record result': 'Recorded' }),
  Recorded: view(experiment, ada, 'Experiment result', 'Ended', 'Recorded', { ...baseline, 'Dec 13': '5% · 7 points lower · below the 6% ceiling' }),
  Worse: view(metric, ada, 'Improvement 17', 'Watch', 'Prediction missed', { ...baseline, 'Dec 13': '15% · 15 of 100 runs', Prediction: 'At most 6%' }, { 'Reopen investigation': 'Investigation' }),
  Investigation: view('Factory / Improvement 17', ada, 'Repeat faults increased', 'Watch', 'Reopened', { ...segment, Result: '15% against a 6% ceiling', 'Run 831': 'Restore timeout on both attempts', 'Run 834': 'Cache eviction on retry' }),
}
