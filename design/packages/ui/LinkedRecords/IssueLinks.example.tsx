// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Every slot shows, so a missing link reads as No link.
import { LinkedRecords } from './LinkedRecords'
import type { Evidence } from '../RecordView/RecordView'

const link = (kind: string, id: string, title: string, state: string, mark: Evidence['mark']): Evidence =>
  ({ kind, id, title, state, mark, values: {}, relation: '', history: '', updated: '2026-12-19T09:20:00Z' })

export default function IssueLinks() {
  return (
    <div className="designed">
      <LinkedRecords
        alarm={false}
        stale={false}
        inspect={index => console.log('inspect', index)}
        items={[
          link('Issue', 'SG-179', 'Release feed times out', 'In progress', 'Routine'),
          link('Pull request', '#312', 'Raise the feed timeout', 'In review', 'Decision'),
          link('Run', 'Run 42', 'Release feed check', 'Failed', 'Watch'),
        ]}
      />
    </div>
  )
}
