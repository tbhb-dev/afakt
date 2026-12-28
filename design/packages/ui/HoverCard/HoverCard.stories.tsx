import React from 'react'
import { expect, within } from 'storybook/test'
import { HoverCard } from './HoverCard'
import { FixturesIssues as issues } from '@afakt/fixtures'
import { interaction } from '@afakt/fixtures'
export default {
  tags: ['experimental'],
  title: 'Components/Hover card',
  component: HoverCard,
  parameters: {
    layout: 'centered',
    docs: {
      story: { inline: false, height: 340 },
      description: {
        component:
          'Tab focuses the link and reveals the preview. The preview is supplemental and contains no focusable controls.',
      },
    },
  },
}
const Example = (
  props: Omit<React.ComponentProps<typeof HoverCard>, 'label' | 'children'>,
) => (
  <HoverCard label={issues[0].assignee} {...props}>
    <strong>{issues[0].title}</strong>
    <span className="muted">
      {issues[0].phase} · {issues[0].assignee}
    </span>
  </HoverCard>
)
export const Default = {
  render: () => <Example />,
  play: async ({ canvasElement }: { canvasElement: HTMLElement }) => {
    const assignee = issues[0].assignee
    await expect(within(canvasElement).getByRole('link', { name: assignee })).toHaveAttribute('href', '#' + assignee)
  },
}
export const Open = () => <Example defaultOpen />
export const Hover = {
  render: Default.render,
  play: interaction('a', 'hover'),
}
export const Focus = {
  render: Default.render,
  play: interaction('a', 'focus'),
}
