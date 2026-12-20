// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Zero counts stay muted, and a positive fault count adds a triangle.
import { CountBadge } from './CountBadge'

export default function JobCounts() {
  return (
    <div className="row">
      <span>Waiting <CountBadge value={4} /></span>
      <span>Running <CountBadge value={0} /></span>
      <span>Failed <CountBadge value={2} fault /></span>
    </div>
  )
}
