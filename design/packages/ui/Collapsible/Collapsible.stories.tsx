import React from 'react'
import { expect, userEvent, within } from 'storybook/test'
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
const DefaultCollapsible = () => <Example />
export const Default = {
  render: () => <DefaultCollapsible />,
  play: async ({ canvasElement }: { canvasElement: HTMLElement }) => {
    const canvas = within(canvasElement)
    const content = `${historyRun.checks.passed} passed · ${historyRun.checks.running} running`
    expect(canvasElement.textContent).not.toContain(content)
    const trigger = canvas.getByRole('button')
    expect(trigger.getAttribute('aria-expanded')).toBe('false')
    await userEvent.click(trigger)
    expect(trigger.getAttribute('aria-expanded')).toBe('true')
    expect(canvasElement.textContent).toContain(content)
  },
}
export const Open = () => <Example defaultOpen />
export const Disabled = () => <Example disabled />
export const Hover = {
  render: () => <DefaultCollapsible />,
  play: interaction('button', 'hover'),
}
export const Focus = {
  render: () => <DefaultCollapsible />,
  play: interaction('button', 'focus'),
}
