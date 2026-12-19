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
export const Disabled = () => <Example disabled />
export const Hover = {
  render: () => <Default />,
  play: interaction('button', 'hover'),
}
export const Focus = {
  render: () => <Default />,
  play: interaction('button', 'focus'),
}
