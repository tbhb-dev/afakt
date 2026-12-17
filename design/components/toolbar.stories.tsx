import React from 'react'
import { Toolbar } from './toolbar'
import { issues } from '../_lib/fixtures'
import { interaction } from '../_lib/interaction'
export default {
  title: 'Components/Toolbar',
  tags: ['autodocs'],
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
