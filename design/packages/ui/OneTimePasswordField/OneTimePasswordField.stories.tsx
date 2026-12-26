import { RecordText } from '../RecordText/RecordText'
import { expect } from 'storybook/test'
import React from 'react'
import { OneTimePasswordField } from './OneTimePasswordField'
import { FixturesHosts as hosts } from '@afakt/fixtures'
import { interaction } from '@afakt/fixtures'
export default {
  tags: ['experimental'],
  title: 'Components/One-time password field',
  component: OneTimePasswordField,
  parameters: {
    layout: 'centered',
    docs: {
      story: { inline: false, height: 340 },
      description: {
        component:
          'Type or paste six digits. Arrow keys move between digits and Backspace removes a digit.',
      },
    },
  },
}
const Example = (props: React.ComponentProps<typeof OneTimePasswordField>) => (
  <div className="rx-stack">
    <RecordText>Verify access to {hosts[0]}</RecordText>
    <OneTimePasswordField {...props} />
    {props.invalid && <span className="rx-error">Code expired</span>}
  </div>
)
export const Default = () => <Example />
export const Partial = () => <Example defaultValue="481" />
export const Complete = () => <Example defaultValue="481320" />
export const ReadOnly = () => <Example readOnly defaultValue="481320" />
export const Invalid = {
  render: () => <Example invalid />,
  play: async ({ canvas }) => {
    await expect(canvas.getAllByLabelText(/Digit/)).toHaveLength(6)
    await expect(canvas.getByLabelText('Digit 6')).toHaveAttribute('aria-invalid', 'true')
  },
}
export const Disabled = () => <Example disabled />
export const Hover = {
  render: () => <Default />,
  play: interaction('input', 'hover'),
}
export const Focus = {
  render: () => <Default />,
  play: interaction('input', 'focus'),
}
