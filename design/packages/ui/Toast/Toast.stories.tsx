import React from 'react'
import { Toast } from './Toast'
import { FixturesHistoryRun as historyRun } from '@afakt/fixtures'
import { interaction } from '@afakt/fixtures'
export default {
  tags: ['experimental'],
  title: 'Components/Toast',
  component: Toast,
  parameters: {
    layout: 'centered',
    docs: {
      story: { inline: false, height: 340 },
      description: {
        component:
          'Enter shows the notification. F8 focuses the viewport. Escape dismisses the toast.',
      },
    },
  },
}
const Example = (props: Partial<React.ComponentProps<typeof Toast>>) => (
  <Toast title={historyRun.issue.id + ' checks'} {...props}>
    {historyRun.checks.passed} passed · {historyRun.checks.running} running
  </Toast>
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
