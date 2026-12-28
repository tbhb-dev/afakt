import React from 'react'
import { expect, within } from 'storybook/test'
import { Button } from '../Button/Button'
import { PageHeader } from '../PageHeader/PageHeader'
import { ActionNeeded } from './ActionNeeded'
import NewSecret from './NewSecret.example'
import NoCommand from './NoCommand.example'

export default { tags: ['experimental'], title: 'Components/Action needed', component: ActionNeeded }

const light = { globals: { mode: 'light' } }

export const Command = { render: () => <NewSecret /> }
export const CommandLight = { ...Command, ...light }
export const LinkAndNoCommand = { render: () => <NoCommand /> }
export const LinkAndNoCommandLight = { ...LinkAndNoCommand, ...light }
export const LongTexts = {
  render: () => (
    <ActionNeeded title="Codex · the primary account for every workload on the computer in the second office"
      state="Needs a new secret before any workload on this computer can start again"
      command="afakt secret rotate codex-login-for-every-workload-on-the-computer-in-the-second-office-and-the-laptop">
      The secret no longer works, and every workload that uses this profile has waited since the provider refused it.
      Sign in again on the server’s computer, or <a href="#help">read what else to try before you do that</a>:
    </ActionNeeded>
  ),
}
export const LongTextsLight = { ...LongTexts, ...light }
export const LongTextsPhone = {
  ...LongTexts,
  parameters: { viewport: { options: { phone: { name: 'Phone', styles: { width: '390px', height: '900px' } } } } },
  globals: { viewport: { value: 'phone' } },
  play: ({ canvasElement }: { canvasElement: HTMLElement }) => {
    const page = canvasElement.ownerDocument.documentElement
    expect(page.clientWidth).toBe(390)
    expect(page.scrollWidth).toBeLessThanOrEqual(page.clientWidth)
  },
}
export const WholePage = {
  render: () => (
    <main>
      <PageHeader title="LLM profiles" asOf="2026-12-28T18:12:00Z" action={<Button>Refresh</Button>}>
        2 of 4 profiles need you
      </PageHeader>
      <NewSecret />
      <NoCommand />
    </main>
  ),
}
export const WholePageLight = { ...WholePage, ...light }
export const NamedRegion = {
  tags: ['test-case'],
  render: () => <NewSecret />,
  play: ({ canvasElement }: { canvasElement: HTMLElement }) => {
    const canvas = within(canvasElement)
    const region = canvas.getByRole('region', { name: 'Codex · primary' })
    expect(within(region).getByRole('heading', { level: 2 })).toHaveTextContent('Codex · primary')
  },
}
