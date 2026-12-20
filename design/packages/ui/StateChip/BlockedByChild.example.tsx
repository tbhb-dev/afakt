// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Replace the state word with its cause when the record names one.
import { StateChip } from './StateChip'

export default function BlockedByChild() {
  return <StateChip state="Watch">Blocked by SG-180 · 3 of 5 waiting</StateChip>
}
