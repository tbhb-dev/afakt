// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// A popover holds a few related settings next to the control that opens it.
import { Popover } from './Popover'

export default function RunFilters() {
  return (
    <Popover label="Run filters">
      <span className="muted">Showing failed runs from the last 24 hours.</span>
    </Popover>
  )
}
