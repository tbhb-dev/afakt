// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// The receipt keeps the command's identifier and its last known stage.
import { CommandReceipt } from './CommandReceipt'

export default function RetryExecuting() {
  return <CommandReceipt action="Retry SG-179" id="cmd-7f3a" stage="Executing" />
}
