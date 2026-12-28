import React from 'react'
import { expect, within } from 'storybook/test'
import { Form } from './Form'
import { FixturesIssues as issues } from '@afakt/fixtures'
import { interaction } from '@afakt/fixtures'
export default {
  tags: ['experimental'],
  title: 'Components/Form',
  component: Form,
  parameters: {
    layout: 'centered',
    docs: {
      story: { inline: false, height: 340 },
      description: {
        component:
          'Mark invalid fields with an outline, an icon and text. Reserve alarm hues for alarms. Tab from the required title through the optional description to submit. Enter submits and focuses the first invalid control.',
      },
    },
  },
}
const Example = (props: Partial<React.ComponentProps<typeof Form>>) => (
  <Form label={issues[0].id + ' title'} initial={issues[0].title} {...props} />
)
export const Default = {
  render: () => <Example />,
  play: async ({ canvasElement }: { canvasElement: HTMLElement }) => {
    await expect(within(canvasElement).getByRole('textbox', { name: issues[0].id + ' title' }))
      .toHaveValue(issues[0].title)
  },
}
export const Invalid = () => <Example invalid />
export const Disabled = () => <Example disabled />
export const Loading = () => <Example loading />
export const Empty = () => <Example initial="" />
export const Hover = {
  render: Default.render,
  play: interaction('input', 'hover'),
}
export const Focus = {
  render: Default.render,
  play: interaction('input', 'focus'),
}
