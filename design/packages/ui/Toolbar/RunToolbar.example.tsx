// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// One toolbar per record: arrow keys move between its controls.
import { Toolbar } from './Toolbar'

export default function RunToolbar() {
  return (
    <div className="designed">
      <Toolbar label="Run 42" />
    </div>
  )
}
