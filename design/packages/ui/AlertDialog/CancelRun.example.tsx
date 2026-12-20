// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Confirm a destructive action and say what it ends. Keep running is the safe default.
import { AlertDialog } from './AlertDialog'

export default function CancelRun() {
  return <AlertDialog label="run 42">The release feed check stops, and its 2 attempts stay in the log.</AlertDialog>
}
