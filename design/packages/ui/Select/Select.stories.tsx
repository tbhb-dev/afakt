import { expect } from 'storybook/test'
import React from 'react'
import { Select } from './Select'
import { FixturesHosts as hosts } from '@afakt/fixtures'
import { interaction } from '@afakt/fixtures'
export default {
  tags: ['experimental'],
  title: 'Components/Select',
  component: Select,
  parameters: {
    layout: 'centered',
    docs: {
      story: { inline: false, height: 340 },
      description: {
        component:
          'Enter opens the list. Use arrows or type a host name, Enter to select and Escape to dismiss.',
      },
    },
  },
}
const Example = (
  props: Omit<React.ComponentProps<typeof Select>, 'options'>,
) => <Select options={hosts} {...props} />
export const Default = () => <Example />
export const Selected = () => <Example defaultValue={hosts[1]} />
export const Open = {
  render: () => <Example defaultOpen />,
  parameters: {
    // Radix hides the page behind an open menu, and axe reports the hidden trigger.
    // Storybook's Vitest runner mounts stories in an unnamed div under body rather than #storybook-root.
    a11y: { context: { exclude: ['#storybook-root', 'body > [data-aria-hidden="true"]'] } },
  },
}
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

export const Named = {
  tags: ['test-case'],
  render: () => <Example label="Owner" />,
  play: async ({ canvas }) => {
    await expect(canvas.getByRole('combobox', { name: 'Owner' })).toHaveAttribute('aria-expanded', 'false')
  },
}
