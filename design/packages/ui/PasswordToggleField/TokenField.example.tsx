// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// The reveal button shows the value without changing focus.
import { PasswordToggleField } from './PasswordToggleField'

export default function TokenField() {
  return <PasswordToggleField aria-label="Access token" />
}
