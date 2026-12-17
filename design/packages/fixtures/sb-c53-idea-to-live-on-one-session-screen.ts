import { steps as issue, releases, tag } from './sb-c48-issue-to-production-journey'
import { steps as alarm, restored } from './sb-c52-alarm-to-verified-correction-journey'
import { disk } from './sb-c50-health-management-operator-screens'
import { head, title } from './detail'

export const delivery = {
  Session: ['', 'Propose plan', 'Proposal'],
  Proposal: ['', 'File issues', 'Members'],
  Members: ['', 'Start build', 'Build'],
  Build: issue.Build,
  Opened: ['', 'Merge', 'Merged'],
  Merged: ['', 'Release web', 'Published'],
  Published: ['', 'Promote to dqt', 'Deployment'],
  Deployment: ['', 'Finish bake and promote', 'Production'],
  Production: ['', 'Verify live version', 'Live'],
  Live: issue.Prd,
  Done: ['', 'Start over', 'Session'],
} as const
export const flows = { delivery, issue, alarm } as const
export type Flow = keyof typeof flows
export const groups = ['Plan', 'Issues', 'Runs', 'Pull requests', 'Releases', 'Deployments', 'Incidents'] as const
type Entry = [typeof groups[number], string, string, string]
const goal = 'After reconnecting, reopen my last board only if I still have access.'
export const digest = releases[0].rows[0].digest
const image = digest.slice(0, 17) + '…' + digest.slice(-6)
const incident = 'INC-72'
export function events(flow: Flow, path: string[]): Entry[][] {
  const fixed = path.includes('Fixed')
  const sha = fixed ? 'c71e5af' : head
  const plan = 'Reconnect'
  const bug = 'SG-192'
  const pr = 'PR #418'
  const review = 'Board tests and type check passed. Mina approved ' + sha + '.'
  const verified = tag + ' · All 12 targets match ' + image
  const changes: Record<string, Entry[]> = {
    Session: [['Plan', plan, 'Goal', goal]],
    Proposal: [['Plan', plan, 'Proposed', 'You said “' + goal + '” Check membership before restoring selection. Test revoked access.']],
    Members: [['Plan', plan, 'Admitted', 'Both issues joined the plan.'],
      ['Issues', bug, 'Todo', title], ['Issues', 'SG-193', 'Todo', 'Cover revoked membership in the reconnect test.']],
    Backlog: [['Issues', bug, 'Backlog', title]],
    Todo: [['Issues', bug, 'Todo', 'Reproduced on board 17. Waiting for SG-191.']],
    Ready: [['Issues', bug, 'Todo', 'SG-191 merged. Ready to build.']],
    Build: [['Issues', bug, 'In progress', 'Build started on the web component.'], ['Runs', 'Run 812', 'Running', 'Build 2 · Restore selection after the membership check.']],
    Opened: [['Issues', bug, 'In review', 'Review the reconnect test.'], ['Runs', 'Run 812', 'Passed', 'Pushed ' + head],
      ['Pull requests', pr, flow === 'delivery' ? 'Approved' : 'In review', flow === 'delivery' ? review : 'Checks passed at ' + head + '. Review pending at this head.']],
    Blocked: [['Pull requests', pr, 'Changes requested', head + ' · Wait for the access response before restoring selection.']],
    Fixed: [['Runs', 'Run 813', 'Passed', 'Pushed ' + sha], ['Pull requests', pr, 'In review', 'Checks passed at ' + sha + '. Fresh review required.']],
    Approved: [['Pull requests', pr, 'Approved', review]],
    Reapproved: [['Pull requests', pr, 'Approved', review]],
    Merged: [['Pull requests', pr, 'Merged', 'Merged ' + sha + ' after checks and approval.']],
    Release: [['Releases', tag, 'Published', 'Image ' + image + ' · Signed attestation sha256:4b07…5ced verified.']],
    Dqt: [['Deployments', 'dqt', 'Baking', 'Applied ' + image + '. Watching reconnect failures.']],
    Prd: [['Deployments', 'dqt', 'Passed', 'Bake complete. No reconnect failures.'],
      ['Deployments', 'prd', flow === 'delivery' ? 'Deployed' : 'Verified', flow === 'delivery' ? 'Promoted ' + image : verified]],
    Live: [['Deployments', 'prd', 'Verified', verified]],
    Done: [['Issues', bug, 'Done', 'Approved PR #418 at ' + sha + '. Merged and verified in prd. Board 17 reopened only for members. ' + verified]],
  }
  if (flow === 'delivery') {
    changes.Published = changes.Release
    changes.Deployment = changes.Dqt
    changes.Production = changes.Prd
    changes.Build.push(['Issues', 'SG-193', 'In progress', 'Run 812 includes the revoked access test.'])
    changes.Opened.push(['Issues', 'SG-193', 'In review', 'The revoked access test passed at ' + head + '.'])
    changes.Done.push(['Issues', 'SG-193', 'Done', 'Revoked members saw the board picker in production.'])
  }
  const correction: Record<string, Entry[]> = {
    Alarm: [['Incidents', incident, 'Alarm', 'Event · DISK-218 · Disk life fell to 24 min on worker-b. Two of three samples breached the reserve. Drain new builds.']],
    Degraded: [['Incidents', incident, 'Degraded', 'New builds drained on worker-b. Independent work continues.']],
    Incident: [['Incidents', incident, 'Open', 'Coord linked DISK-218. Replay the export without staging.']],
    Diagnosis: [['Incidents', incident, 'Diagnosed', 'Removing the staging copy restored 42 min of disk life.'],
      ['Issues', 'SG-201', 'In progress', disk.pr]],
    Merged: [['Runs', 'Run 826', 'Passed', 'Build 2 · Account for staging bytes.'], ['Pull requests', 'PR #426', 'Merged', 'Checks and review passed at ' + disk.candidate]],
    Cleared: [['Incidents', incident, 'Cleared', 'Disk life recovered. Keep the drain until verification.']],
    Report: [['Issues', 'SG-201', 'In review', 'FRACAS · Independent replay and comparable field volume required.']],
    Verified: [['Issues', 'SG-201', 'Done', 'Independent replay failed before and passed after the fix. Disk life held at 42 min under equal load.']],
    Nominal: [['Incidents', incident, 'Nominal', restored.at(-1)!.effect]],
    Stuck: [['Pull requests', 'PR #426', 'Stuck correction', 'Same finding on ' + disk.heads.join(', ') + '. Escalated to Alex for triage. Drain remains.']],
  }
  return path.map(step => flow === 'alarm' ? correction[step] : changes[step])
}
