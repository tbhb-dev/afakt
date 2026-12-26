import React from 'react'
import { expect, userEvent, within } from 'storybook/test'
import { AlertDialog } from './AlertDialog'
import { FixturesHistoryRun as historyRun } from '@afakt/fixtures'
import { interaction } from '@afakt/fixtures'
export default {
  tags: ['experimental'],
  title: 'Components/Alert dialog',
  component: AlertDialog,
  parameters: {
    layout: 'centered',
    docs: {
      story: { inline: false, height: 340 },
      description: {
        component:
          'Enter opens confirmation with focus on Keep running. Tab stays inside. Escape cancels.',
      },
    },
  },
}
const Example = (
  props: Omit<React.ComponentProps<typeof AlertDialog>, 'label' | 'children'>,
) => (
  <AlertDialog label={historyRun.issue.id} {...props}>
    Stop {historyRun.name} with {historyRun.checks.running} checks still
    running?
  </AlertDialog>
)
export const Default = () => <Example />
export const Open = () => <Example defaultOpen />
export const Disabled = {
  render: () => <Example disabled />,
  play: async ({ canvasElement }: { canvasElement: HTMLElement }) => {
    const canvas = within(canvasElement)
    const trigger = canvas.getByRole('button')
    expect(trigger.hasAttribute('disabled')).toBe(true)
    await userEvent.click(trigger)
    expect(within(document.body).queryByText(/checks still running\?/)).toBeNull()
    expect(within(document.body).queryByRole('alertdialog')).toBeNull()
  },
}
export const Hover = {
  render: () => <Default />,
  play: interaction('button', 'hover'),
}
export const Focus = {
  render: () => <Default />,
  play: interaction('button', 'focus'),
}
