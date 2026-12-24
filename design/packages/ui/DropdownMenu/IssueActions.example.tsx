// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Menu items are actions on one record. An unavailable item stays, and text beside the menu says why.
import { DropdownMenu as R } from 'radix-ui'
import { DropdownMenu } from './DropdownMenu'

export default function IssueActions() {
  return (
    <>
      <DropdownMenu label="SG-179">
        <span className="reticle"><R.Item className="rx-item">Assign to Grace Okafor</R.Item></span>
        <span className="reticle">
          <R.CheckboxItem className="rx-item" defaultChecked>
            <R.ItemIndicator>✓ </R.ItemIndicator>Watch issue
          </R.CheckboxItem>
        </span>
        <span className="reticle"><R.Item disabled className="rx-item">Close</R.Item></span>
      </DropdownMenu>
      <p className="muted">Close is unavailable while checks run.</p>
    </>
  )
}
