import React from 'react'
import type { StoryObj } from '@storybook/react-vite'
import { expect, fireEvent, fn, within } from 'storybook/test'
import { DateAndTimeRange } from './DateAndTimeRange'

export default { tags: ['experimental'], title: 'Components/Date and time range', component: DateAndTimeRange }

export const Default = () => {
  const [range, setRange] = React.useState({ start: '2026-12-17T08:00', end: '2026-12-17T12:00' })
  return <DateAndTimeRange {...range} onChange={setRange} />
}

export const ReversedEndpoints: StoryObj<typeof DateAndTimeRange> = {
  tags: ['test-case'],
  args: { start: '2026-12-17T12:00', end: '2026-12-17T11:00', onChange: fn() },
  play: async ({ args, canvasElement }) => {
    const end = within(canvasElement).getByLabelText<HTMLInputElement>('End')
    await expect(end.checkValidity()).toBe(false)
    await fireEvent.change(end, { target: { value: '2026-12-17T13:00' } })
    await expect(args.onChange).toHaveBeenCalledWith({ start: args.start, end: '2026-12-17T13:00' })
  },
}
