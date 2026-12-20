// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// The trigger names what opens. Tab stays inside the dialog and Escape closes it.
import { Button } from '../Button/Button'
import { Dialog } from './Dialog'

export default function IssueDialog() {
  return (
    <Dialog
      trigger={<Button>View SG-179</Button>}
      title="Release feed times out"
      description="SG-179 · In progress · Assigned to Ada Chen"
    />
  )
}
