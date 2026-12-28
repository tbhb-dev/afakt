import { ContextMenu as R } from 'radix-ui'
import React from 'react'
import { expect, userEvent, within } from 'storybook/test'
import { ContextMenu } from './ContextMenu'
import { FixturesIssues as issues } from '@afakt/fixtures'
import { interaction } from '@afakt/fixtures'
export default {
  tags: ['experimental'],
  title: 'Components/Context menu',
  component: ContextMenu,
  parameters: {
    layout: 'centered',
    docs: {
      story: { inline: false, height: 340 },
      description: {
        component:
          'Shift+F10 or the Menu key opens actions. Arrows move, Enter selects and Escape closes.',
      },
    },
  },
}
const Example = (
  props: Omit<React.ComponentProps<typeof ContextMenu>, 'label' | 'children'>,
) => (
  <ContextMenu label={issues[0].id} {...props}>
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
  </ContextMenu>
)
export const Default = () => <Example />
export const Disabled = {
  render: () => <Example disabled />,
  play: async ({ canvasElement }: { canvasElement: HTMLElement }) => {
    const canvas = within(canvasElement)
    const trigger = canvas.getByRole('button')
    expect(trigger.hasAttribute('disabled')).toBe(true)
    await userEvent.click(trigger)
    expect(within(document.body).queryByText(`Assign to ${issues[1].assignee}`)).toBeNull()
    expect(within(document.body).queryByRole('menu')).toBeNull()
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
export const Open = {
  render: () => <Default />,
  parameters: {
    // Radix hides the page behind an open menu, and axe reports the hidden trigger.
    // Storybook's Vitest runner mounts stories in an unnamed div under body rather than #storybook-root.
    a11y: { context: { exclude: ['#storybook-root', 'body > [data-aria-hidden="true"]'] } },
  },
  play: async ({ canvasElement }: { canvasElement: HTMLElement }) => {
    const button = canvasElement.querySelector('button')!
    button.focus()
    await userEvent.keyboard('{Shift>}{F10}{/Shift}')
  },
}
