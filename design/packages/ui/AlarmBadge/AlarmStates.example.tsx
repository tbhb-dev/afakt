// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// The state changes the fill, the outline, and the second word. The level stays.
import { AlarmBadge } from './AlarmBadge'

export default function AlarmStates() {
  return (
    <div className="designed">
      <div className="row"><AlarmBadge level="now" state="open" /> Merge queue stopped</div>
      <div className="row"><AlarmBadge level="now" state="acknowledged" /> Release uploads fail</div>
      <div className="row"><AlarmBadge level="today" state="shelved" /> Archive volume almost full</div>
      <div className="row"><AlarmBadge level="today" state="ended" /> Signing key expires</div>
      <div className="row"><AlarmBadge level="today" state="closed" /> Runner offline</div>
    </div>
  )
}
