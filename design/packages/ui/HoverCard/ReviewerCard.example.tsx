// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// A preview on hover or focus. The link still opens the full record.
import { HoverCard } from './HoverCard'

export default function ReviewerCard() {
  return (
    <HoverCard label="SG-179">
      <span className="muted">Release feed times out · In progress · Ada Chen</span>
    </HoverCard>
  )
}
