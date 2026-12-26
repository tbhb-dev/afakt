import React from 'react'
import { expect, within } from 'storybook/test'
import { Label } from './Label'
import { FixturesIssues as issues } from '@afakt/fixtures'
import { interaction } from '@afakt/fixtures'
export default {
  tags: ['experimental'],
  title: 'Components/Label',
  component: Label,
  parameters: {
    layout: 'centered',
    docs: {
      story: { inline: false, height: 340 },
      description: {
        component:
          'Tab focuses the associated input. Clicking the label focuses it too.',
      },
    },
  },
}
const Example = ({ disabled = false }) => {
  const id = React.useId()
  return (
    <div className="rx-stack">
      <Label htmlFor={id}>Assignee for {issues[0].id}</Label>
      <span className="reticle">
        <input
          className="rx-input"
          id={id}
          disabled={disabled}
          defaultValue={issues[0].assignee}
        />
      </span>
    </div>
  )
}
export const Default = {
  render: () => <Example />,
  play: async ({ canvasElement }: { canvasElement: HTMLElement }) => {
    const canvas = within(canvasElement)
    await expect(canvas.getByLabelText('Assignee for ' + issues[0].id)).toBe(canvas.getByRole('textbox'))
  },
}
export const Disabled = () => <Example disabled />
export const Hover = {
  render: Default.render,
  play: interaction('input', 'hover'),
}
export const Focus = {
  render: Default.render,
  play: interaction('input', 'focus'),
}
