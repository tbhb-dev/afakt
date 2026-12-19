import React from 'react'
import { Toggle } from './Toggle'
import { FixturesIssues as issues } from '@afakt/fixtures'
import { interaction } from '@afakt/fixtures'
export default {
  tags: ['experimental'],
  title: 'Components/Toggle',
  component: Toggle,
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

export const Default = () => <Toggle>Pin {issues[0].id}</Toggle>
export const Pressed = () => <Toggle defaultPressed>Pin {issues[0].id}</Toggle>
export const Disabled = () => <Toggle disabled>Pin {issues[0].id}</Toggle>
export const Hover = {
  render: () => <Default />,
  play: interaction('button', 'hover'),
}
export const Focus = {
  render: () => <Default />,
  play: interaction('button', 'focus'),
}
