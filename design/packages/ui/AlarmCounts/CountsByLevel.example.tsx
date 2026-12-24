// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Only levels with alarms appear. Missing data is unknown, never zero.
import { AlarmCounts } from './AlarmCounts'

export default function CountsByLevel() {
  return (
    <div className="designed">
      <AlarmCounts counts={{ now: 1, today: 2 }} />
      <AlarmCounts counts={{ now: 0, today: 0 }} />
      <AlarmCounts />
    </div>
  )
}
