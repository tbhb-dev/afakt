import { RecordText } from '../RecordText/RecordText'
import { expect, userEvent } from 'storybook/test'
import React from 'react'
import { PasswordToggleField } from './PasswordToggleField'
import { FixturesHosts as hosts } from '@afakt/fixtures'
import { interaction } from '@afakt/fixtures'
export default {
  tags: ['experimental'],
  title: 'Components/Password toggle field',
  component: PasswordToggleField,
  parameters: {
    layout: 'centered',
    docs: {
      story: { inline: false, height: 340 },
      description: {
        component:
          'Tab to Show or Hide. Space or Enter toggles visibility without changing the password.',
      },
    },
  },
}
const Example = (props: React.ComponentProps<typeof PasswordToggleField>) => (
  <div className="rx-stack">
    <RecordText>{hosts[1]} password</RecordText>
    <PasswordToggleField
      aria-label="Host password"
      defaultValue="demo-only"
      {...props}
    />
  </div>
)
export const Default = () => <Example />
export const Visible = () => <Example defaultVisible />
export const Empty = () => <Example defaultValue="" />
export const Invalid = () => <Example invalid />
export const Disabled = () => <Example disabled />
export const Hover = {
  render: () => <Default />,
  play: interaction('input', 'hover'),
}
export const Focus = {
  render: () => <Default />,
  play: interaction('input', 'focus'),
}

export const Reveal = {
  tags: ['test-case'],
  render: () => <Example />,
  play: async ({ canvas }) => {
    const field = canvas.getByLabelText('Host password')
    await expect(field).toHaveAttribute('type', 'password')
    await userEvent.click(canvas.getByRole('button'))
    await expect(field).toHaveAttribute('type', 'text')
  },
}
