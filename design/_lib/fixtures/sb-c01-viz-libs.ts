export const overdue = [['Review', 6], ['Fix', 3], ['Merge', 1]] as const
export const ages = [['Author', 22], ['Review', 52], ['Fix', 28]] as const

import type { Workflow } from '../../data-visualization/metro/routes'

type Snapshot = {
  title: string
  path: string[]
  // Waiting, oldest minutes, limit minutes, faults.
  queues: Record<string, [number, number, number, number]>
  pending?: string
  moving?: string
}
export const snapshots: Record<Workflow, Snapshot> = {
  issue: {
    title: 'Issue · Show cycle progress',
    path: ['Backlog','Refinement','Work','Backlog','Refinement','Work'],
    queues: { Backlog: [24,108,180,0], Refinement: [8,46,60,1], Work: [6,32,45,0], Closure: [2,7,15,0] },
    moving: 'Refinement',
  },
  pr: {
    title: 'Pull request · Repair release feed',
    path: ['Ready','Review','Merge'], pending: 'Done',
    queues: { Ready: [4,9,15,0], Review: [5,21,30,0], Fix: [3,24,30,1], Merge: [2,6,10,0] },
  },
  build: {
    title: 'Build · Release feed worker',
    path: ['Launch','Author','Pull request'],
    queues: { Launch: [1,2,10,0], Author: [6,32,45,0], 'Pull request': [12,53,60,1] },
  },
  plan: {
    title: 'Plan · Stabilize release checks',
    path: ['Read','Validate','Track'],
    queues: { Read: [1,3,5,0], Track: [9,80,120,0], Stalled: [1,148,120,1] },
  },
  incident: {
    title: 'Incident · Runner capacity loss',
    path: ['Intake','Triage','Response','Triage','Response','Evidence'],
    queues: { Triage: [2,9,15,0], Evidence: [1,437,720,0] },
  },
  change: {
    title: 'Change · Rotate runner credentials',
    path: ['Intake','Approval','Pull','Verify'],
    queues: { Approval: [2,14,30,0], Pull: [4,6,15,0], Verify: [1,2,10,0] },
  },
}
export const busy = { ...snapshots.issue, pending: 'Closure', queues: {
  ...snapshots.issue.queues, Work: [128,124,45,12] as [number, number, number, number],
} }
