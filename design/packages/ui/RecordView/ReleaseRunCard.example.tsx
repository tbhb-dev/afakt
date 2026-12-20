// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// One run record shown as a card, with its fields in the given order.
import { RecordView, type Evidence } from './RecordView'

const run: Evidence = {
  kind: 'Run',
  id: 'Run 42',
  title: 'Release feed check',
  revision: 57,
  state: 'Waiting for review',
  mark: 'Decision',
  values: { Revision: 'r57', Attempts: 2, Started: '2026-12-19T09:12:00Z', Owner: undefined },
  relation: 'Checks SG-179',
  history: 'Retried once after a timeout',
  updated: '2026-12-19T09:20:00Z',
}

export default function ReleaseRunCard() {
  return (
    <div className="designed">
      <RecordView record={run} layout="card" label="Run" fields={['Revision', 'Attempts', 'Started', 'Owner']} className="run-card" />
    </div>
  )
}
