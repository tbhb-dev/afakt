// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Signed in, the control shows the account and opens a menu to log out.
import { AccountControl } from './AccountControl'

export default function SignedIn() {
  return (
    <AccountControl
      account={{ state: 'signed-in', login: 'ada', initials: 'AC' }}
      onLogin={() => {}}
      onLogout={() => console.log('log out')}
    />
  )
}
