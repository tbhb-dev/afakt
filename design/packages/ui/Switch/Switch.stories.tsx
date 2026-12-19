import React from 'react'
import { Switch } from './Switch'
import { FixturesHistoryRun as historyRun } from '@afakt/fixtures'
import { interaction } from '@afakt/fixtures'
export default {
  tags: ['experimental'],
  title: 'Components/Switch',
  component: Switch,
  parameters: {
    layout: 'centered',
    docs: {
      story: { inline: false, height: 340 },
      description: {
        component: 'Use neutral gray 12 for active and hovered switches. Tab to focus. Press Space or Enter to activate.',
      },
    },
  },
}

export const Default = () => <Switch>Watch {historyRun.issue.id}</Switch>
export const Checked = () => (
  <Switch defaultChecked>Watch {historyRun.issue.id}</Switch>
)
export const Disabled = () => (
  <Switch disabled>Watch {historyRun.issue.id}</Switch>
)
export const Invalid = () => (
  <Switch aria-invalid>Watch {historyRun.issue.id}</Switch>
)
export const Hover = {
  render: () => <Default />,
  play: interaction('button', 'hover'),
}
export const Focus = {
  render: () => <Default />,
  play: interaction('button', 'focus'),
}
