// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// The shell frames one page with navigation, the time zone toggle and the account.
import { AppShell } from './AppShell'

export default function IssuesShell() {
  return (
    <AppShell defaultCurrent="Issues">
      <p>SG-179 · Release feed times out</p>
    </AppShell>
  )
}
