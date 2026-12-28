import '@afakt/ui/styles.css'
import { AppShell, AppShellContent, AppShellHeader, AppShellLeftPanel, AppShellPanelButton } from '@afakt/ui/AppShell'
import { Outlet } from 'react-router'

export function Frame() {
  return (
    <AppShell>
      <AppShellHeader>
        <AppShellPanelButton panel="left" label="Navigation" />
        <strong>afakt</strong>
      </AppShellHeader>
      <AppShellLeftPanel label="Navigation">
        <nav aria-label="Main" />
      </AppShellLeftPanel>
      <AppShellContent>
        <Outlet />
      </AppShellContent>
    </AppShell>
  )
}
