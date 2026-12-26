import { interaction } from '@afakt/fixtures'
import { SbC24ComponentGapsRelease as release } from '@afakt/fixtures'
import { Example } from '@afakt/fixtures'
import React from 'react'
import { expect, within } from 'storybook/test'
import { ApprovalRequest } from './ApprovalRequest'

export default { tags: ['experimental'], title: 'Components/Approval request', component: ApprovalRequest }
export const Default = () => (
  <div className="designed">
    <ApprovalRequest />
    <ApprovalRequest blocked />
  </div>
)
export const Rejected = () => (
  <div className="designed">
    <ApprovalRequest reject receipt="Rejected" />
  </div>
)

export const Eligible = () => <Example><ApprovalRequest /></Example>
export const Unavailable = {
  render: () => <Example><ApprovalRequest blocked /></Example>,
  play: ({ canvasElement }: { canvasElement: HTMLElement }) => {
    const request = within(within(canvasElement).getByRole('article'))
    expect(request.getByRole('status').textContent).toContain('Unavailable')
  },
}
export const LongText = () => <Example><ApprovalRequest scope={release} /></Example>
export const Submitting = () => <Example><ApprovalRequest receipt="Submitting" /></Example>
export const Accepted = () => <Example><ApprovalRequest receipt="Accepted" /></Example>
export const Executing = () => <Example><ApprovalRequest receipt="Executing" /></Example>
export const Verified = () => <Example><ApprovalRequest receipt="Verified" /></Example>
export const Undone = () => <Example><ApprovalRequest receipt="Undone" /></Example>
export const Expired = () => <Example><ApprovalRequest receipt="Expired" /></Example>

export const Hover = {
  render: () => <Eligible />,
  play: interaction('.designed article button', 'hover'),
}

export const Focus = {
  render: () => <Eligible />,
  play: interaction('.designed article button', 'focus'),
}
