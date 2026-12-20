// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// A side panel holds supporting detail beside the main record.
import { SidePanel } from './SidePanel'

export default function RunNotes() {
  return (
    <div className="designed">
      <SidePanel>
        <h3>Run 42</h3>
        <p>Failed twice on the release feed. Retry allowed once more.</p>
      </SidePanel>
    </div>
  )
}
