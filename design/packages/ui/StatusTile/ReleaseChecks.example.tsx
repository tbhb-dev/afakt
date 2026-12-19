// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Each check keeps its place, and its status reads as a word, not only a lamp.
import { StatusTile } from './StatusTile'

export default function ReleaseChecks() {
  return (
    <div className="designed row">
      <StatusTile check="Main build" status="Go" value="Passed 4 min ago" />
      <StatusTile check="Review" status="Watch" value="1 of 2 approvals" />
      <StatusTile check="Docs deploy" status="Unknown" value="No report since 13:40" />
    </div>
  )
}
