import React from 'react'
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
export const Disabled = () => <Example disabled />
export const Hover = {
  render: () => <Default />,
  play: interaction('button', 'hover'),
}
export const Focus = {
  render: () => <Default />,
  play: interaction('button', 'focus'),
}
