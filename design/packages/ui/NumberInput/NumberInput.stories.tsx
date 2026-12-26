import React from 'react'
import { expect, userEvent, within } from 'storybook/test'
import { NumberInput } from './NumberInput'

export default { tags: ['experimental'], title: 'Components/Number input', component: NumberInput }

export const Default = {
  render: () => <NumberInput label="Timeout" min={1} max={60} unit="minutes" defaultValue={5} required />,
  play: async ({ canvasElement }: { canvasElement: HTMLElement }) => {
    const input = within(canvasElement).getByRole<HTMLInputElement>('spinbutton', { name: 'Timeout (1–60 minutes)' })
    for (const value of [0, 1, 60, 61]) {
      await userEvent.clear(input)
      await userEvent.type(input, String(value))
      await expect(input.checkValidity()).toBe(value === 1 || value === 60)
    }
    await userEvent.clear(input)
    await userEvent.type(input, '5')
  },
}
