import { interaction } from '@afakt/fixtures'
import { FixturesIssues as issues } from '@afakt/fixtures'
import React from 'react'
import { Button } from '../Button/Button'
import { Dialog } from './Dialog'

export default {
  tags: ['experimental'],
  title: 'Components/Dialog',
  component: Dialog,
  parameters: {
    layout: 'centered',
    docs: {
      story: { inline: false, height: 340 },
      description: {
        component:
          'Enter opens the dialog. Tab stays inside and Escape closes it.',
      },
    },
  },
}
const Example = ({ defaultOpen = false, disabled = false }) => (
  <div className="row">
    <Dialog
      defaultOpen={defaultOpen}
      trigger={<Button disabled={disabled}>View issue</Button>}
      title={issues[0].title}
      description="SG-184 · Refinement · Assigned to Ada"
    />
  </div>
)

export const Default = () => <Example />
export const Open = () => <Example defaultOpen />
export const Disabled = () => <Example disabled />
export const Focus = {
  render: () => <Default />,
  play: interaction('button', 'focus'),
}
export const Hover = {
  render: () => <Default />,
  play: interaction('button', 'hover'),
}
