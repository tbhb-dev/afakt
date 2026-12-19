import React from 'react'
import { Collapsible } from './Collapsible'
import { FixturesHistoryRun as historyRun } from '@afakt/fixtures'
import { interaction } from '@afakt/fixtures'
export default {
  tags: ['experimental'],
  title: 'Components/Collapsible',
  component: Collapsible,
  parameters: {
    layout: 'centered',
    docs: {
      story: { inline: false, height: 340 },
      description: {
        component: 'Tab to focus. Press Space or Enter to activate.',
      },
    },
  },
}
const Example = (
  props: Omit<React.ComponentProps<typeof Collapsible>, 'label'>,
) => (
  <Collapsible label={historyRun.issue.id + ' checks'} {...props}>
    {historyRun.checks.passed} passed · {historyRun.checks.running} running
  </Collapsible>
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
