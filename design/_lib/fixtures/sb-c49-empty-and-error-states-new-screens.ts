import { issues } from './sb-c46-native-issue-status'

export const nextRetry = '2026-12-14T15:39:12Z'
export const failures = {
  agent: ['Production deploy agent unreachable', 'Check the connection to the production agent, then retry.'],
  lock: ['Can’t read the production lock file', 'Check that the deploy agent can read the signed lock, then retry.'],
  registry: ['Release registry unreachable', 'Check the registry connection, then retry to load component versions.'],
  statuses: ['Couldn’t load planning statuses', 'Check access to the GitHub project, then retry.'],
  missing: ['Issue SG-192 not found', 'Check the issue number and your project access, then retry.'],
}
export const blockedIssues = issues
  .filter(issue => issue.status === 'Todo' || issue.status === 'Backlog')
  .map(issue => ({ ...issue, blockedBy: ['SG-191'] }))
