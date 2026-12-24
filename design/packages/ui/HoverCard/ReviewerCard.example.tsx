// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// A preview on hover or focus. The link goes to the element on this page whose ID is the label.
import { HoverCard } from './HoverCard'

export default function ReviewerCard() {
  return (
    <>
      <p id="SG-179">Release feed times out · In progress · Ada Chen</p>
      <HoverCard label="SG-179">
        <span className="muted">Release feed times out · In progress · Ada Chen</span>
      </HoverCard>
    </>
  )
}
