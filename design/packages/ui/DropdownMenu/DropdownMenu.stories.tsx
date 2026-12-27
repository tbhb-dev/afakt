import { DropdownMenu as R } from 'radix-ui'
import React from 'react'
import { expect, userEvent, within } from 'storybook/test'
import { DropdownMenu } from './DropdownMenu'
import { FixturesIssues as issues } from '@afakt/fixtures'
import { interaction } from '@afakt/fixtures'
export default {
  tags: ['experimental'],
  title: 'Components/Dropdown menu',
  component: DropdownMenu,
  parameters: {
    layout: 'centered',
    docs: {
      story: { inline: false, height: 340 },
      description: {
        component:
          'Enter or Space opens the menu. Use arrows to navigate, Enter to choose and Escape to close.',
      },
    },
  },
}
const Example = (
  props: Omit<React.ComponentProps<typeof DropdownMenu>, 'label' | 'children'>,
) => (
  <DropdownMenu label={issues[0].id} {...props}>
    <span className="reticle"><R.Item className="rx-item">Assign to {issues[1].assignee}</R.Item></span>
    <span className="reticle">
      <R.CheckboxItem className="rx-item" defaultChecked>
        <R.ItemIndicator>✓ </R.ItemIndicator>Watch issue
      </R.CheckboxItem>
    </span>
    <span className="reticle">
      <R.Item disabled className="rx-item">
        Archive issue
      </R.Item>
    </span>
  </DropdownMenu>
)
export const Default = () => <Example />
export const Open = {
  render: () => <Example defaultOpen />,
  parameters: {
    // Radix hides the page behind an open menu, and axe reports the hidden trigger.
    // Storybook's Vitest runner mounts stories in an unnamed div under body rather than #storybook-root.
    a11y: { context: { exclude: ['#storybook-root', 'body > [data-aria-hidden="true"]'] } },
  },
}
export const Disabled = {
  render: () => <Example disabled />,
  play: async ({ canvasElement }: { canvasElement: HTMLElement }) => {
    const trigger = within(canvasElement).getByRole('button', { name: `${issues[0].id} actions ▾` })
    await expect(trigger).toBeDisabled()
    await userEvent.click(trigger)
    await expect(within(document.body).queryByText('Archive issue')).toBeNull()
  },
}
export const Hover = {
  render: () => <Default />,
  play: interaction('button', 'hover'),
}
export const Focus = {
  render: () => <Default />,
  play: interaction('button', 'focus'),
}
