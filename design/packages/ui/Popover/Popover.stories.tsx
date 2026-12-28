import { expect, userEvent, within } from 'storybook/test'
import React from 'react'
import { Popover } from './Popover'
import { FixturesIssues as issues } from '@afakt/fixtures'
import { interaction } from '@afakt/fixtures'
export default {
  tags: ['experimental'],
  title: 'Components/Popover',
  component: Popover,
  parameters: {
    layout: 'centered',
    docs: {
      story: { inline: false, height: 340 },
      description: {
        component:
          'Enter opens details. Tab to Close or use Escape to return focus.',
      },
    },
  },
}
const Example = (
  props: Omit<React.ComponentProps<typeof Popover>, 'label' | 'children'>,
) => (
  <Popover label={issues[0].id} {...props}>
    <strong>{issues[0].title}</strong>
    <span className="muted">
      {issues[0].phase} · {issues[0].assignee}
    </span>
  </Popover>
)
export const Default = () => <Example />
export const Open = () => <Example defaultOpen />
export const Disabled = {
  render: () => <Example disabled />,
  play: async ({ canvas }) => {
    const trigger = canvas.getByRole('button')
    await expect(trigger).toBeDisabled()
    await userEvent.click(trigger)
    // The panel opens in a portal, outside the story's root.
    await expect(within(document.body).queryByText(issues[0].title)).toBeNull()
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
