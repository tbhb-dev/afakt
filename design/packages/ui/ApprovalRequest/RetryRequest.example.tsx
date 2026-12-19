// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Approve once, Widen and Decline stay separate, and the receipt shows each step after a choice.
import { ApprovalRequest } from './ApprovalRequest'

export default function RetryRequest() {
  return (
    <div className="designed">
      <ApprovalRequest scope="Release feed" />
    </div>
  )
}
