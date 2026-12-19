// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Each reading sits on the same scale as its normal range, with the value and
// unit in the same place on every row. An unknown reading says so.
import { RangeIndicator } from './RangeIndicator'

const lastGood = '2026-12-19T14:00:00Z'

export default function QueueAgeInRange() {
  return (
    <div className="designed">
      <RangeIndicator name="Build queue" value={42} target={[0, 60]} lastGood={lastGood} />
      <RangeIndicator name="Review queue" value={14} target={[0, 30]} lastGood={lastGood} />
      <RangeIndicator name="Merge queue" value={null} target={[0, 30]} lastGood={lastGood} />
    </div>
  )
}
