// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Show reveals the token. A click on it also moves focus to the input.
import { PasswordToggleField } from './PasswordToggleField'

export default function TokenField() {
  return <PasswordToggleField aria-label="Access token" />
}
