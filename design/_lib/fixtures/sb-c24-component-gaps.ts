import { snapshots } from './sb-c01-viz-libs'
import { issues } from '../fixtures'

export const release = 'Restore signed release manifests for offline installations after the primary registry fails over to its standby replica'
export const backlog = [{ ...issues[1], title: release }, ...issues.slice(2, 4)]
export const completed = {
  ...snapshots.pr,
  title: 'Pull request · ' + release,
  path: [...snapshots.pr.path, 'Done'],
  pending: undefined,
  queues: {},
}
export const observations = {
  Pass: 'HTTP 200 in 840 ms',
  Mismatch: 'HTTP 503 after the standby registry refused the signature verification request for the production release manifest.',
  Pending: 'Waiting for the registry response',
  Missing: 'No response recorded',
  Superseded: 'Replaced by the successful check on r44',
}
export const definition = 'A release manifest lists the files in a release and their checksums. The installer verifies the signature before it downloads any files from a standby registry.'
export const history = {
  Rising: [2, 3, 4, 6, 8],
  Falling: [9, 7, 5, 3, 2],
  Steady: [4, 4, 4, 4, 4],
  Gaps: [3, 4, null, 7, 6],
  InsufficientHistory: [null, null, null, null, 3],
  Empty: [null, null, null, null, null],
}
export const inReview = {
  ...snapshots.pr,
  path: ['Ready', 'Review'],
  pending: undefined,
}
export const retry = {
  ...inReview,
  path: ['Ready', 'Review', 'Fix', 'Ready'],
  moving: 'Ready',
}
export const waiting = {
  ...inReview,
  path: ['Ready'],
  queues: {},
}
