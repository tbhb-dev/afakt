// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Arm the switch, then confirm within 30 seconds to hold the queue.
import { SelectBeforeOperate } from './SelectBeforeOperate'

export default function HoldMergeQueue() {
  return <SelectBeforeOperate action="Hold the merge queue" onConfirm={() => {}} />
}
