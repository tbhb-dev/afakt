import React from 'react'
import { Switch } from './switch'
import { historyRun } from '../_lib/fixtures'
import { interaction } from '../_lib/interaction'
export default {
  title: 'Components/Switch',
  tags: ['autodocs'],
  component: Switch,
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
