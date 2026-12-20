// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// A shorter window for an action the operator confirms right away.
import { SelectBeforeOperate } from './SelectBeforeOperate'

export default function ShortTimeout() {
  return (
    <SelectBeforeOperate
      action="Cancel run 42 of SG-179"
      timeoutSeconds={10}
      onConfirm={() => console.log('cancel run 42')}
    />
  )
}
