import React from 'react'
import { expect, userEvent, within } from 'storybook/test'
import type { StoryObj } from '@storybook/react-vite'
import { SbC26OperatorDayMorning as morning } from '@afakt/fixtures'
import { Journey } from '../journeys/stories/journey'

export default {
  title: 'Experiences/Showcase/Operator day',
  parameters: { layout: 'fullscreen' },
}

export const Play: StoryObj = {
  render: () => <Journey flow={morning} start="Inbox" />,
  async play({ canvasElement, step }) {
    const canvas = within(canvasElement)
    await step('Check the inbox timestamp in both zones', async () => {
      const toggle = within(await canvas.findByLabelText('Time zone'))
      const local = toggle.getByText('Local')
      const utc = toggle.getByText('UTC')
      const first = local.dataset.state === 'on' ? local : utc
      const other = first === local ? utc : local
      await userEvent.click(other)
      await expect(other).toHaveAttribute('data-state', 'on')
      await userEvent.click(first)
    })

    let key = 'Inbox'
    while (key !== 'Standard') {
      const [label, next] = Object.entries(morning[key].actions)[0]
      await step(label, async () => {
        const screen = within(await canvas.findByTestId(key))
        await userEvent.click(screen.getByRole('button', { name: label }))
        const destination = within(await canvas.findByTestId(next))
        await expect(destination.getByRole('heading', { name: morning[next].title })).toBeVisible()
      })
      key = next
    }
    await expect(canvas.getByText(morning.Approved.record)).toBeVisible()
  },
}
