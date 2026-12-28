import { expect } from 'storybook/test'
import React from 'react'
import { RadioGroup } from './RadioGroup'
import { FixturesHosts as hosts } from '@afakt/fixtures'
import { interaction } from '@afakt/fixtures'
export default {
  tags: ['experimental'],
  title: 'Components/Radio group',
  component: RadioGroup,
  parameters: {
    layout: 'centered',
    docs: {
      story: { inline: false, height: 340 },
      description: {
        component:
          'Use neutral gray 12 for selected and hovered options. Tab to the control. Arrow keys move between choices. Space selects the focused option.',
      },
    },
  },
}
const Example = (
  props: Omit<React.ComponentProps<typeof RadioGroup>, 'options'>,
) => <RadioGroup aria-label="Run host" options={hosts} {...props} />
export const Default = () => <Example />
export const Selected = {
  render: () => <Example defaultValue={hosts[1]} />,
  play: async ({ canvas }) => {
    await expect(canvas.getByRole('radio', { name: hosts[0] })).toHaveAttribute('aria-checked', 'false')
    await expect(canvas.getByRole('radio', { name: hosts[1] })).toHaveAttribute('aria-checked', 'true')
  },
}
export const Horizontal = () => <Example orientation="horizontal" />
export const Invalid = () => <Example invalid />
export const Disabled = () => <Example disabled />
export const Hover = {
  render: () => <Default />,
  play: interaction('button', 'hover'),
}
export const Focus = {
  render: () => <Default />,
  play: interaction('button', 'focus'),
}
