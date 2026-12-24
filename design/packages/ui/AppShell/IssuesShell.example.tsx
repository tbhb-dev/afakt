// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// The shell frames one page with navigation, the alarm counts, the time zone toggle and the account.
import { AppShell } from './AppShell'

export default function IssuesShell() {
  return (
    <AppShell defaultCurrent="Issues" counts={{ now: 0, today: 2 }}>
      <p>SG-179 · Release feed times out</p>
    </AppShell>
  )
}
