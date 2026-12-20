// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Right-click, the Menu key or Shift+F10 opens the same actions as the row's menu.
import { ContextMenu as R } from 'radix-ui'
import { ContextMenu } from './ContextMenu'

export default function RowActions() {
  return (
    <ContextMenu label="SG-179">
      <span className="reticle"><R.Item className="rx-item">Assign to Grace Okafor</R.Item></span>
      <span className="reticle"><R.Item className="rx-item">Copy link</R.Item></span>
    </ContextMenu>
  )
}
