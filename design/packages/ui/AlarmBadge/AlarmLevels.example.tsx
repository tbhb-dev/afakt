// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// The symbol and the word carry the level, so it stays readable without color.
import { AlarmBadge } from './AlarmBadge'

export default function AlarmLevels() {
  return (
    <div className="designed">
      <div className="row"><AlarmBadge level="now" state="open" /> Merge queue stopped · 3 runners</div>
      <div className="row"><AlarmBadge level="today" state="open" /> Signing key expires · 1 registry</div>
    </div>
  )
}
