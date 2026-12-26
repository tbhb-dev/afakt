import React from 'react'
import { expect, userEvent, within } from 'storybook/test'
import { ToggleGroup } from './ToggleGroup'
import { FixturesHosts as hosts } from '@afakt/fixtures'
import { interaction } from '@afakt/fixtures'
export default {
  tags: ['experimental'],
  title: 'Components/Toggle group',
  component: ToggleGroup,
  parameters: {
    layout: 'centered',
    docs: {
      story: { inline: false, height: 340 },
      description: {
        component:
          'Tab to the control. Arrow keys move between choices. Space selects the focused option.',
      },
    },
  },
}
const Example = (
  props: Omit<
    Extract<React.ComponentProps<typeof ToggleGroup>, { type: 'single' }>,
    'options' | 'type'
  >,
) => (
  <ToggleGroup type="single" aria-label="Run host" options={hosts} {...props} />
)
export const Default = () => <Example />
export const Selected = () => <Example defaultValue={hosts[1]} />
export const Vertical = () => <Example orientation="vertical" />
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
export const Multiple = () => (
  <ToggleGroup
    type="multiple"
    aria-label="Run hosts"
    options={hosts}
    defaultValue={hosts.slice(0, 2)}
  />
)
export const SelectMultiple = {
  tags: ['test-case'],
  render: () => <ToggleGroup type="multiple" aria-label="Status" options={['Open', 'Closed']} />,
  play: async ({ canvasElement }: { canvasElement: HTMLElement }) => {
    const open = within(canvasElement).getByRole('button', { name: 'Open' })
    await userEvent.click(open)
    await expect(open).toHaveAttribute('aria-pressed', 'true')
  },
}
