// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// One labeled section the reader opens when they need the detail.
import { Collapsible } from './Collapsible'

export default function RetryNotes() {
  return (
    <div className="designed">
      <Collapsible label="Why run 42 retried">The release feed timed out after 2s, and the check allows one retry.</Collapsible>
    </div>
  )
}
