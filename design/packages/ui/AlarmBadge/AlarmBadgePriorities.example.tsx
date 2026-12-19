// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Priority reads from the number and symbol alone, so these badges
// stay distinct when color is removed.
import { AlarmBadge } from './AlarmBadge'

export default function AlarmBadgePriorities() {
  return (
    <div className="designed">
      <AlarmBadge priority={1} count="3 runners" cause="Restore the merge queue" />
      <AlarmBadge priority={2} count="1 registry" cause="Renew the signing key" />
      <AlarmBadge priority={3} count="2 volumes" cause="Archive build logs" />
    </div>
  )
}
