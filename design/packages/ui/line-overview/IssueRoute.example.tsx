// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// An issue that has moved to Work, with a fault and a long wait at Closure.
// Select a stop to read its queue.
import { LineOverview } from './line-overview'

export default function IssueRoute() {
  return (
    <LineOverview
      workflow="issue"
      snapshot={{
        title: 'SG-179 Release feed times out',
        path: ['Backlog', 'Refinement', 'Work'],
        queues: { Backlog: [6, 40, 120, 0], Refinement: [2, 15, 60, 0], Work: [4, 95, 90, 1], Closure: [3, 30, 60, 0] },
        pending: 'Closure',
      }}
      updated="2026-12-19T14:05:00Z"
    />
  )
}
