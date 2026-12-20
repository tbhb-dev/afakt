// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Acknowledged, shelved and returned alarms keep their priority and cause.
import { AlarmBadge } from './AlarmBadge'

export default function AlarmBadgeHandling() {
  return (
    <div className="designed">
      <AlarmBadge priority={1} count="3 runners" cause="Restore the merge queue" acknowledged />
      <AlarmBadge priority={3} count="2 volumes" cause="Archive build logs" handling="Shelved" />
      <AlarmBadge priority={2} count="1 registry" cause="Renew the signing key" active={false} />
    </div>
  )
}
