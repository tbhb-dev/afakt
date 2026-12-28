import { interaction } from '@afakt/fixtures'
import { FixturesIssues as issues } from '@afakt/fixtures'
import React from 'react'
import { expect, within } from 'storybook/test'
import { Button } from '../Button/Button'
import { Tooltip } from './Tooltip'

export default {
  tags: ['experimental'],
  title: 'Components/Tooltip',
  component: Tooltip,
  parameters: {
    layout: 'centered',
    docs: {
      story: { inline: false, height: 340 },
      description: {
        component: 'Tab to reveal the hint. Escape dismisses it.',
      },
    },
  },
}
const Example = ({ defaultOpen = false, disabled = false }) => (
  <div className="row">
    <Tooltip
      defaultOpen={defaultOpen}
      text="Ready for work, with no open dependencies"
    >
      <Button disabled={disabled}><code>{issues[2].id}</code> readiness</Button>
    </Tooltip>
  </div>
)

export const Default = () => <Example />
Default.play = ({ canvasElement }: { canvasElement: HTMLElement }) => {
  expect(within(canvasElement).getByRole('button', { name: `${issues[2].id} readiness` })).toBeInTheDocument()
}
export const Open = () => <Example defaultOpen />
export const Disabled = () => <Example disabled />
export const Focus = {
  render: () => <Default />,
  play: interaction('button', 'focus'),
}
export const Hover = {
  render: () => <Default />,
  play: interaction('button', 'hover'),
}
