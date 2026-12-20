// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Each area names all three priorities, zero counts included.
import { AlarmCounts } from './AlarmCounts'

export default function CountsByArea() {
  return (
    <div className="designed">
      <AlarmCounts alarms={[
        { area: 'Builds', priority: 1, acknowledged: false },
        { area: 'Builds', priority: 2, acknowledged: true },
        { area: 'Reviews', priority: 3, acknowledged: true },
      ]} />
    </div>
  )
}
