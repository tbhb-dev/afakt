// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Six digits, one per box. Pasting the full code fills every box.
import { OneTimePasswordField } from './OneTimePasswordField'

export default function SignInCode() {
  return <OneTimePasswordField aria-label="Sign-in code" />
}
