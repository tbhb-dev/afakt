import React from 'react'
import { userEvent, within } from 'storybook/test'
import { delivery } from '../../../../_lib/fixtures/sb-c53-idea-to-live-on-one-session-screen'
import { Journey } from './session-journey'

export default {
  title: 'Experiences/Shared/Journeys/From idea to live version',
  parameters: { layout: 'fullscreen' },
  render: ({ start }: { start: string }) => <Journey key={start} flow="delivery" start={start} />,
}

export const Session = { args: { start: 'Session' } }
export const Proposal = { args: { start: 'Proposal' } }
export const Members = { args: { start: 'Members' } }
export const Build = { args: { start: 'Build' } }
export const Opened = { args: { start: 'Opened' } }
export const Merged = { args: { start: 'Merged' } }
export const Published = { args: { start: 'Published' } }
export const Deployment = { args: { start: 'Deployment' } }
export const Production = { args: { start: 'Production' } }
export const Live = { args: { start: 'Live' } }
export const Done = { args: { start: 'Done' } }

export const Play = {
  ...Session,
  play: async ({ canvasElement }: { canvasElement: HTMLElement }) => {
    const canvas = within(canvasElement)
    const click = (name: string) => userEvent.click(canvas.getByRole('button', { name }))
    for (const [step, [, action]] of Object.entries(delivery)) {
      if (step === 'Done') break
      if (step === 'Opened') {
        const toggle = canvas.getByTestId('toggle-linked')
        const collapsed = toggle.getAttribute('aria-expanded') === 'false'
        if (collapsed) await userEvent.click(toggle)
        await userEvent.click(canvas.getByTestId('row-PR #418'))
        await click('Open full page')
        await click('Back to Linked')
        await click('Back')
        if (collapsed) await click('Close')
      }
      await click(action)
    }
  },
}
