// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// When delivery is unknown, look up the original receipt before offering a retry.
import { CommandReceipt } from './CommandReceipt'

export default function DeliveryUnknown() {
  return (
    <CommandReceipt
      action="Retry SG-179"
      id="cmd-7f3a"
      stage="Delivery unknown"
      onLookup={id => console.log('look up', id)}
    />
  )
}
