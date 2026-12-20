// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// The same record as a list row keeps its fields and their order.
import { RecordView, type Evidence } from './RecordView'

const run: Evidence = {
  kind: 'Run',
  id: 'Run 42',
  title: 'Release feed check',
  revision: 57,
  state: 'Waiting for review',
  mark: 'Decision',
  values: { Revision: 'r57', Attempts: 2 },
  relation: 'Checks SG-179',
  history: 'Retried once after a timeout',
  updated: '2026-12-19T09:20:00Z',
}

export default function ReleaseRunRow() {
  return (
    <div className="designed">
      <RecordView record={run} layout="list-row" label="Run" fields={['Revision', 'Attempts']} className="run-list-row" />
    </div>
  )
}
