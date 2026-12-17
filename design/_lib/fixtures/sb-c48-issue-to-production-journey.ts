import { checks, commits, head, title } from './detail'
import { sample } from './times'
import { promotion } from './sb-c44-promotion-path-in-deploy-screens'
import { componentReleases } from './sb-c45-component-releases'

export const steps = {
  Backlog: ['Backlog', 'Verify defect', 'Todo'],
  Todo: ['Todo · Waiting for SG-191', 'Clear blocker', 'Ready'],
  Ready: ['Todo · Ready to build', 'Start build', 'Build'],
  Build: ['In progress · Run 812', 'Open PR #418', 'Opened'],
  Opened: ['In review · PR #418', 'Approve head', 'Approved'],
  Blocked: ['In review · Changes requested', 'Run fix', 'Fixed'],
  Fixed: ['In review · Run 813 pushed a fix', 'Approve new head', 'Reapproved'],
  Approved: ['In review · Approved', 'Merge', 'Merged'],
  Reapproved: ['In review · Fix approved', 'Merge', 'Merged'],
  Merged: ['Merged · CI passed', 'Release web', 'Release'],
  Release: ['Released · Attestation verified', 'Promote to dqt', 'Dqt'],
  Dqt: ['dqt · Baking', 'Finish bake and promote', 'Prd'],
  Prd: ['prd · Bake passed', 'Close issue', 'Done'],
  Done: ['Done · Production verified', 'Start over', 'Backlog'],
} as const
export type Step = keyof typeof steps

function later(at: string, minutes: number) {
  return new Date(Date.parse(at) + minutes * 60000).toISOString()
}

const web = componentReleases('Typical')[0].rows[0]
export const tag = 'factory/web/' + web.version
export const releases = [{ name: 'web', rows: [{
  ...web, at: later(web.at, 120), notes: ['#418 ' + title], env: 'Awaiting dqt',
}] }]

// Keep the bake interval and move the rollout after the board checks.
export function rollout(state: 'Baking' | 'Typical') {
  const data = promotion(state)
  for (const step of data.steps) if (step[2]) step[2] = later(step[2], 120)
  for (const lock of data.locks) {
    if (lock.signed >= web.at) lock.signed = later(lock.signed, 120)
    lock.rows = lock.rows.filter(row => row.name === 'web')
  }
  return data
}

const fix = 'c71e5af'
export function pullRequest(step: Step, fixed: boolean) {
  const reviewed = fixed ? later(sample.reviewed, 12) : sample.reviewed
  return {
    head: fixed ? fix : head, reviewed, merged: step === 'Merged',
    updated: step === 'Opened' ? sample.published : step === 'Fixed' ? sample.moved
      : step === 'Merged' ? later(reviewed, 2) : reviewed,
    commits: fixed ? [[fix, 'Wait for board access before restoring selection', sample.moved], ...commits] : commits,
    checks: step === 'Blocked' ? [checks[3], checks[1], checks[2]]
      : fixed ? checks.map(([name, at, ...rest]) => [name, later(at, 12), ...rest]) : checks,
  }
}

const counts = { Backlog: 1, Todo: 2, Ready: 3, Build: 4, Done: undefined }
export function isPlanning(step: Step): step is keyof typeof counts {
  return step in counts
}

export function issue(step: keyof typeof counts, fixed: boolean) {
  const pr = pullRequest(step, fixed)
  const events = [
    [sample.created, 'Ada Chen', 'Filed SG-192 under SG-160.'],
    [sample.priorStart, 'Ada Chen', 'Verified the defect and moved it to Todo.'],
    [sample.start, 'Sam Park', 'Closed SG-191. No blockers remain.'],
    [sample.started, 'Run 812', 'Started the build. SG-192 moved to In progress.'],
    [sample.published, 'Run 812', 'Opened PR #418. SG-192 moved to In review.'],
    ...(fixed ? [[sample.reviewed, 'Review 31', 'Requested changes on ' + head + '.'],
      [sample.moved, 'Run 813', 'Pushed ' + fix + '.']] : []),
    [pr.reviewed, 'Review 31', 'Approved PR #418 at ' + pr.head + '.'],
    [later(pr.reviewed, 2), 'Merge agent', 'Merged PR #418 after all required checks passed.'],
    [releases[0].rows[0].at, 'Release agent', tag + ' · Attestation verified.'],
    [later(web.at, 128), 'Deploy agent', 'Applied the web image to dqt.'],
    [later(web.at, 165), 'Deploy agent', 'Verified the same digest in prd after the bake.'],
    [later(web.at, 166), 'Ada Chen', 'Closed SG-192 as Done.'],
  ]
  return {
    status: step === 'Build' ? 'In progress' : step === 'Ready' ? 'Todo' : step,
    head: pr.head, blockedBy: step === 'Todo' ? ['SG-191'] : [],
    events: events.slice(0, counts[step]).reverse(),
  }
}
