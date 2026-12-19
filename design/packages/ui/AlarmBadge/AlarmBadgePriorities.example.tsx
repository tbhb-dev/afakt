// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Each priority keeps its number and symbol, so it reads the same in grayscale.
import { AlarmBadge } from './AlarmBadge'

export default function AlarmBadgePriorities() {
  return (
    <div className="designed">
      <AlarmBadge priority={1} count="2 hosts" cause="Drain before disk exhaustion" />
      <AlarmBadge priority={2} count="4 hosts" cause="Reassign stalled builds" />
      <AlarmBadge priority={3} count="1 host" cause="Check standby capacity" />
    </div>
  )
}
