import { expect, userEvent, within } from 'storybook/test'
import { SbC42AccountAndSignInStatesSignedInAccount as signedInAccount } from '@afakt/fixtures'
import React from 'react'
import { AppShell } from './AppShell'

export default {
  tags: ['experimental'],
  title: 'Components/App shell',
  component: AppShell,
  parameters: {
    layout: 'fullscreen',
    viewport: {
      options: {
        phone: { name: 'Phone', styles: { width: '390px', height: '900px' } },
        desktop: {
          name: 'Desktop',
          styles: { width: '77rem', height: '48rem' },
        },
      },
    },
  },
  globals: { viewport: { value: 'desktop' } },
  render: (args) => (
    <AppShell {...args}>
      <p className="muted">No issues assigned to you.</p>
    </AppShell>
  ),
}

export const Expanded = {
  args: { defaultCollapsed: false },
  play: ({ canvasElement }: { canvasElement: HTMLElement }) => {
    const canvas = within(canvasElement)
    expect(canvas.getByRole('navigation', { name: 'Workspaces' })).toBeTruthy()
    expect(canvasElement.textContent).toContain('No issues assigned to you.')
    expect(canvas.getByRole('region', { name: 'Alarm counts' }).textContent).toContain('Alarms unknown')
  },
}
export const Collapsed = { args: { defaultCollapsed: true } }
export const WithAlarms = {
  render: () => (
    <AppShell counts={{ now: 1, today: 2 }}>
      <p className="muted">No issues assigned to you.</p>
    </AppShell>
  ),
  play: ({ canvasElement }: { canvasElement: HTMLElement }) => {
    const canvas = within(canvasElement)
    expect(canvas.getByRole('region', { name: 'Alarm counts' }).textContent).toBe('FactoryNow 1Today 2')
  },
}

export const Knowledge = {
  args: { defaultCollapsed: true, defaultCurrent: 'Reading a document' },
  render: (args) => (
    <AppShell {...args}>
      <p>Restore the last verified session before reconnecting the client.</p>
    </AppShell>
  ),
}

export const SignedIn = { args: { defaultAccount: signedInAccount } }
export const SignedOut = { args: { defaultAccount: { state: 'signed-out' } } }
export const SigningIn = { args: { defaultAccount: { state: 'signing-in' } } }
export const SessionExpired = { args: { defaultAccount: { state: 'expired' } } }
export const IdentityUnavailable = { args: { defaultAccount: { state: 'unavailable' } } }
export const Phone = {
  ...SignedIn,
  globals: { viewport: { value: 'phone' } },
}
export const KeyboardFocus = {
  ...SignedIn,
  parameters: {
    // Radix hides the page behind an open menu, and axe reports the hidden trigger.
    // Storybook's Vitest runner mounts stories in an unnamed div under body rather than #storybook-root.
    a11y: { context: { exclude: ['#storybook-root', 'body > [data-aria-hidden="true"]'] } },
  },
  play: async ({ canvas }) => {
    canvas.getByRole('button', { name: /Alex/ }).focus()
    await userEvent.keyboard('{ArrowDown}')
  },
}
