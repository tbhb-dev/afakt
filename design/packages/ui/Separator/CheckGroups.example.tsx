// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// A rule between two groups of facts that belong to different records.
import { Separator } from './Separator'

export default function CheckGroups() {
  return (
    <div className="designed stack">
      <p>Run 42 · Failed · 2 attempts</p>
      <Separator />
      <p>Run 43 · Passed · 1 attempt</p>
    </div>
  )
}
