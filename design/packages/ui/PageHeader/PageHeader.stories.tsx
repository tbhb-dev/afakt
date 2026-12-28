import React, { useState } from 'react'
import { expect, userEvent, within } from 'storybook/test'
import { Button } from '../Button/Button'
import { PageHeader } from './PageHeader'

const asOf = '2026-12-28T18:12:00Z'
const refresh = <Button>Refresh</Button>

export default {
  tags: ['experimental'],
  title: 'Components/Page header',
  component: PageHeader,
  args: { title: 'LLM profiles', asOf, action: refresh, children: '1 of 4 profiles needs you' },
}

const light = { globals: { mode: 'light' } }

export const Everything = {}
export const EverythingLight = { ...light }
export const BeforeFirstAnswer = { args: { asOf: undefined, children: 'Asking the server' } }
export const BeforeFirstAnswerLight = { ...BeforeFirstAnswer, ...light }
export const WithoutButton = { args: { action: undefined } }
export const WithoutButtonLight = { ...WithoutButton, ...light }
export const LongTitleAndLine = {
  args: {
    title: 'LLM profiles of every workload on the computer in the second office, and their providers',
    children: '1 of 4 profiles needs you, and the server doesn’t answer for the three others, so what they show is from the last answer',
  },
}
export const LongTitleAndLineLight = { ...LongTitleAndLine, ...light }
export const LongTitleAndLinePhone = {
  ...LongTitleAndLine,
  parameters: { viewport: { options: { phone: { name: 'Phone', styles: { width: '390px', height: '900px' } } } } },
  globals: { viewport: { value: 'phone' } },
  play: ({ canvasElement }: { canvasElement: HTMLElement }) => {
    const page = canvasElement.ownerDocument.documentElement
    expect(page.clientWidth).toBe(390)
    expect(page.scrollWidth).toBeLessThanOrEqual(page.clientWidth)
  },
}

function Refreshing() {
  const [answered, setAnswered] = useState(false)
  return (
    <PageHeader title="LLM profiles" asOf={answered ? asOf : undefined}
      action={<Button onClick={() => setAnswered(true)}>Refresh</Button>}>
      {answered ? '1 of 4 profiles needs you' : 'Asking the server'}
    </PageHeader>
  )
}

export const ChangedLine = {
  tags: ['test-case'],
  render: () => <Refreshing />,
  play: async ({ canvasElement }: { canvasElement: HTMLElement }) => {
    const canvas = within(canvasElement)
    const status = canvas.getByRole('status')
    expect(status.textContent).toBe('Asking the server')
    expect(canvasElement.querySelector('time')).toBeNull()
    await userEvent.click(canvas.getByRole('button', { name: 'Refresh' }))
    expect(canvas.getByRole('status')).toBe(status)
    expect(status.textContent).toBe('1 of 4 profiles needs you')
    const time = canvasElement.querySelector('time')
    expect(time).toHaveAttribute('datetime', asOf)
    expect(status).not.toContainElement(time)
  },
}
