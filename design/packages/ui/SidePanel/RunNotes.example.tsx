// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Select a record to open its detail in the side panel, and close it to return focus.
import { SidePanel } from './SidePanel'

export default function RunNotes() {
  return (
    <div className="designed">
      <SidePanel
        records={[
          { title: 'Release feed times out', id: 'SG-179', phase: 'In progress', readiness: 'Ready' },
          { title: 'Retry limit too low', id: 'SG-182', phase: 'Todo', readiness: 'Needs review' },
        ]}
      />
    </div>
  )
}
