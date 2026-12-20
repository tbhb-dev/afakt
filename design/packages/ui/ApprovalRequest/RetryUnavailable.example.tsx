// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Without retry permission, the actions stay focusable and say why they do nothing.
import { ApprovalRequest } from './ApprovalRequest'

export default function RetryUnavailable() {
  return (
    <div className="designed">
      <ApprovalRequest blocked />
    </div>
  )
}
