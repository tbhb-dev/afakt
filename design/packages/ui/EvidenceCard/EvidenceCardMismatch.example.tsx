// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// The card puts the expected and observed results side by side for one attempt.
import { EvidenceCard } from './EvidenceCard'

export default function EvidenceCardMismatch() {
  return (
    <div className="designed">
      <EvidenceCard
        state="Mismatch"
        revision="r42"
        attempt="2026-12-18T14:05:00Z"
        observed="HTTP 503 in 1.2 seconds"
        source="https://ci.example/checks/release-feed/r42"
      />
    </div>
  )
}
