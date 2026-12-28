// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// One page of a web app: a header, two links and the content.
import { AppShell, AppShellContent, AppShellHeader, AppShellLeftPanel, AppShellPanelButton } from './AppShellParts'

export default function ServerPage() {
  return (
    <AppShell>
      <AppShellHeader>
        <AppShellPanelButton panel="left" label="Navigation" />
        <strong>afakt</strong>
      </AppShellHeader>
      <AppShellLeftPanel label="Navigation">
        <nav aria-label="Main">
          <a href="#workspace" aria-current="page">Server</a> <a href="#workspace">Clients</a>
        </nav>
      </AppShellLeftPanel>
      <AppShellContent>
        <h1>Server</h1>
        <p>One server is running.</p>
      </AppShellContent>
    </AppShell>
  )
}
