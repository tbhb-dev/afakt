// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// During a refresh the table keeps the last observation and says when it was taken.
import { DataTable } from './DataTable'

type Run = { id: string; branch: string; state: string; minutes: number }

const runs: Run[] = [
  { id: 'run-4182', branch: 'agent/docs-patterns', state: 'Passed', minutes: 14 },
  { id: 'run-4183', branch: 'agent/guest-kernel', state: 'Running', minutes: 9 },
  { id: 'run-4184', branch: 'main', state: 'Queued', minutes: 0 },
]

export default function StaleRuns() {
  return (
    <div className="designed">
      <DataTable
        label="runs"
        snapshot="2026-12-19T21:32:00Z"
        stale
        records={runs}
        columns={[
          { id: 'id', label: 'Run', width: 120, value: run => run.id },
          { id: 'branch', label: 'Branch', width: 200, value: run => run.branch },
          { id: 'state', label: 'State', width: 100, value: run => run.state },
          { id: 'minutes', label: 'Minutes', width: 100, value: run => run.minutes },
        ]}
      />
    </div>
  )
}
