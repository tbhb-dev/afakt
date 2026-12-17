export type Stop = {
  name: string
  state: 'Traversed' | 'Current' | 'Possible' | 'Stale' | 'Terminal'
  queue: number
  minutes: number
  limit: number
  faults: number
  onward: string
  returns?: string
  unknown?: boolean
  branch?: boolean
  moving?: string
}
export const issue: Stop[] = [
  {
    name: 'Backlog',
    state: 'Traversed',
    queue: 24,
    minutes: 108,
    limit: 180,
    faults: 0,
    onward: 'Admitted → Refinement',
  },
  {
    name: 'Refinement',
    state: 'Traversed',
    queue: 8,
    minutes: 46,
    limit: 60,
    faults: 1,
    onward: 'Ready and eligible → Work',
    moving: 'SG-184',
  },
  {
    name: 'Work',
    state: 'Current',
    queue: 6,
    minutes: 32,
    limit: 45,
    faults: 0,
    onward: 'Merged → Closure',
    returns: 'Failed attempt → Ready in Refinement',
  },
  {
    name: 'Closure',
    state: 'Possible',
    queue: 2,
    minutes: 7,
    limit: 15,
    faults: 0,
    onward: 'Verified → Closed',
  },
  {
    name: 'Closed',
    state: 'Terminal',
    queue: 0,
    minutes: 0,
    limit: 0,
    faults: 0,
    onward: 'Exit',
  },
]
export const review: Stop[] = [
  {
    name: 'Author',
    state: 'Traversed',
    queue: 7,
    minutes: 41,
    limit: 60,
    faults: 0,
    onward: 'PR opened → Ready',
    moving: 'PR #418',
  },
  {
    name: 'Ready',
    state: 'Traversed',
    queue: 4,
    minutes: 9,
    limit: 15,
    faults: 0,
    onward: 'Eligible → Review · Checks fail → Fix · Policy approval → Merge',
  },
  {
    name: 'Review',
    state: 'Traversed',
    queue: 5,
    minutes: 21,
    limit: 30,
    faults: 0,
    onward: 'Blocked → Fix · Go → Merge',
    returns: 'Interrupted → Ready',
  },
  {
    name: 'Fix',
    state: 'Current',
    queue: 3,
    minutes: 24,
    limit: 30,
    faults: 1,
    onward: '',
    returns: 'Repaired → Ready',
  },
  {
    name: 'Merge',
    state: 'Possible',
    queue: 2,
    minutes: 6,
    limit: 10,
    faults: 0,
    onward: 'Authorized and merged → Exit',
    returns: 'Push → Ready · Repair → Fix',
  },
]
export const build: Stop[] = [
  {
    name: 'Author',
    state: 'Traversed',
    queue: 6,
    minutes: 32,
    limit: 45,
    faults: 0,
    moving: 'Build SG-184',
    onward: 'Opened → PRs · Already on main → Done · Attempts spent → Failed',
    returns: 'Unmet → Author',
  },
  {
    name: 'PRs',
    state: 'Current',
    queue: 12,
    minutes: 53,
    limit: 60,
    faults: 1,
    onward: 'All ended → Done · Oversize → Split · Fault → Failed',
  },
  {
    name: 'Done',
    state: 'Terminal',
    queue: 0,
    minutes: 0,
    limit: 0,
    faults: 0,
    onward: 'Exit',
  },
  {
    name: 'Split',
    branch: true,
    state: 'Possible',
    queue: 2,
    minutes: 14,
    limit: 30,
    faults: 0,
    onward: 'Sizing failed → Failed',
    returns: 'Parts launched or override → PRs',
  },
  {
    name: 'Failed',
    branch: true,
    state: 'Terminal',
    queue: 0,
    minutes: 0,
    limit: 0,
    faults: 0,
    onward: 'Exit',
  },
]
