import React from 'react'
import { Toolbar } from './Toolbar'
import { FixturesIssues as issues } from '@afakt/fixtures'
import { interaction } from '@afakt/fixtures'
export default {
  tags: ['experimental'],
  title: 'Components/Toolbar',
  component: Toolbar,
  parameters: {
    layout: 'centered',
    docs: {
      story: { inline: false, height: 340 },
      description: {
        component:
          'Tab enters the toolbar. Arrow keys move between tools. Space toggles Watch.',
      },
    },
  },
}
const Example = (props: Partial<React.ComponentProps<typeof Toolbar>>) => (
  <Toolbar label={issues[0].id} {...props} />
)
export const Default = () => <Example />
export const Pressed = () => <Example pressed />
export const Disabled = () => <Example disabled />
export const Vertical = () => <Example orientation="vertical" />
export const Hover = {
  render: () => <Default />,
  play: interaction('button', 'hover'),
}
export const Focus = {
  render: () => <Default />,
  play: interaction('button', 'focus'),
}
