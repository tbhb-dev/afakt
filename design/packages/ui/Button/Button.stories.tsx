import { interaction } from '@afakt/fixtures'
import React from 'react'
import { expect, fn, userEvent, within } from 'storybook/test'
import { Button } from './Button'
import ButtonActions from './ButtonActions.example'
import ButtonLink from './ButtonLink.example'
import ButtonLoading from './ButtonLoading.example'
import ButtonPrimary from './ButtonPrimary.example'

export default {
  tags: ['experimental'],
  title: 'Components/Button',
  component: Button,
  parameters: {
    layout: 'centered',
    docs: {
      story: { inline: false, height: 340 },
      description: {
        component: 'Keep the primary button quiet with a bold label and a gray 12 outline. Tab to focus and press Enter or Space to activate.',
      },
    },
  },
}
export const Default = ButtonActions

export const Focus = {
  render: () => <Default />,
  play: interaction('button', 'focus'),
}
export const Hover = {
  render: () => <Default />,
  play: interaction('button', 'hover'),
}
export const Primary = ButtonPrimary
export const Disabled = {
  args: { disabled: true, onClick: fn(), children: 'Submit' },
  render: (args: React.ComponentProps<typeof Button>) => <Button {...args} />,
  play: async ({ args, canvasElement }: { args: React.ComponentProps<typeof Button>; canvasElement: HTMLElement }) => {
    const canvas = within(canvasElement)
    await userEvent.click(canvas.getByRole('button', { name: 'Submit' }))
    expect(args.onClick).not.toHaveBeenCalled()
  },
}
export const Loading = ButtonLoading
export const AsLink = ButtonLink
