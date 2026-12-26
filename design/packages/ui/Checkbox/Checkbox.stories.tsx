import React from 'react'
import { expect, userEvent, within } from 'storybook/test'
import { Checkbox } from './Checkbox'
import { FixturesIssues as issues } from '@afakt/fixtures'
import { interaction } from '@afakt/fixtures'
export default {
  tags: ['experimental'],
  title: 'Components/Checkbox',
  component: Checkbox,
  parameters: {
    layout: 'centered',
    docs: {
      story: { inline: false, height: 340 },
      description: {
        component: 'Use neutral gray 12 for checked and hovered boxes. Tab to focus. Space checks or clears the box.',
      },
    },
  },
}

const DefaultCheckbox = () => <Checkbox>Include {issues[0].id}</Checkbox>
export const Default = {
  render: () => <DefaultCheckbox />,
  play: async ({ canvasElement }: { canvasElement: HTMLElement }) => {
    const canvas = within(canvasElement)
    const control = canvas.getByRole('checkbox', { name: `Include ${issues[0].id}` })
    expect(control.getAttribute('aria-checked')).toBe('false')
    await userEvent.click(control)
    expect(control.getAttribute('aria-checked')).toBe('true')
  },
}
export const Checked = () => (
  <Checkbox defaultChecked>Include {issues[0].id}</Checkbox>
)
export const Disabled = () => (
  <Checkbox disabled>Include {issues[0].id}</Checkbox>
)
export const Invalid = () => (
  <Checkbox aria-invalid>Include {issues[0].id}</Checkbox>
)
export const Indeterminate = () => (
  <Checkbox defaultChecked="indeterminate">Include {issues[0].id}</Checkbox>
)
export const Hover = {
  render: () => <DefaultCheckbox />,
  play: interaction('button', 'hover'),
}
export const Focus = {
  render: () => <DefaultCheckbox />,
  play: interaction('button', 'focus'),
}
