// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// A unit follows the number. With a unit, zero shows a dash.
import { CountBadge } from './CountBadge'

export default function CountWithUnit() {
  return (
    <div className="row">
      <span>Queue age <CountBadge value={45} unit=" min" /></span>
      <span>Backlog <CountBadge value={0} unit=" min" /></span>
    </div>
  )
}
