import React from 'react'
import { expect, userEvent, within } from 'storybook/test'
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
export const Activation = {
  tags: ['test-case'],
  render: () => <Switch>Notify</Switch>,
  play: async ({ canvasElement }: { canvasElement: HTMLElement }) => {
    const control = within(canvasElement).getByRole('switch', { name: 'Notify' })
    await expect(control).toHaveAttribute('aria-checked', 'false')
    await userEvent.click(control)
    await expect(control).toHaveAttribute('aria-checked', 'true')
  },
}
