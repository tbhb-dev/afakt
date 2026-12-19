// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// A dashboard exception leads with the value against its target.
import { RangeIndicator } from './RangeIndicator'

export default function RunnerSlotsAgainstTarget() {
  return (
    <div className="designed">
      <RangeIndicator name="Free runner slots" value={2} target={[4, 12]} unit="slots" lastGood="2026-12-19T22:10:00Z" />
    </div>
  )
}
