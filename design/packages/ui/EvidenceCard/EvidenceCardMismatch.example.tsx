// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// A slow response is a mismatch even when the status is right: the card
// puts the expected and observed results side by side for one attempt.
import { EvidenceCard } from './EvidenceCard'

export default function EvidenceCardMismatch() {
  return (
    <div className="designed">
      <EvidenceCard
        state="Mismatch"
        revision="r57"
        attempt="2026-12-19T09:12:00Z"
        observed="HTTP 200 in 3.4 seconds"
        source="https://ci.example/checks/release-feed/r57"
      />
    </div>
  )
}
