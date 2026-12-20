// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// A popover holds a few related settings next to the control that opens it.
import { Popover } from './Popover'

export default function RunFilters() {
  return (
    <Popover label="Run filters">
      <label><input type="checkbox" defaultChecked /> Failed runs only</label>
      <label>
        Window{' '}
        <select defaultValue="24h">
          <option value="1h">Last hour</option>
          <option value="24h">Last 24 hours</option>
          <option value="7d">Last 7 days</option>
        </select>
      </label>
    </Popover>
  )
}
