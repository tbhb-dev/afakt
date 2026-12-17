import { interaction } from '@afakt/fixtures'
import { SbC24ComponentGapsRelease as release } from '@afakt/fixtures'
import { Example } from '@afakt/fixtures'
import React from 'react'
import { OperatorConfirmation } from './OperatorConfirmation'

export default { title: 'Components/Operator confirmation', component: OperatorConfirmation }
export const Default = () => (
  <div className="designed">
    <OperatorConfirmation />
    <OperatorConfirmation blocked />
  </div>
)
export const Rejected = () => (
  <div className="designed">
    <OperatorConfirmation reject receipt="Rejected" />
  </div>
)

export const Eligible = () => <Example><OperatorConfirmation /></Example>
export const Unavailable = () => <Example><OperatorConfirmation blocked /></Example>
export const LongText = () => <Example><OperatorConfirmation scope={release} /></Example>
export const Submitting = () => <Example><OperatorConfirmation receipt="Submitting" /></Example>
export const Accepted = () => <Example><OperatorConfirmation receipt="Accepted" /></Example>
export const Executing = () => <Example><OperatorConfirmation receipt="Executing" /></Example>
export const Verified = () => <Example><OperatorConfirmation receipt="Verified" /></Example>
export const Undone = () => <Example><OperatorConfirmation receipt="Undone" /></Example>
export const Expired = () => <Example><OperatorConfirmation receipt="Expired" /></Example>

export const Hover = {
  render: () => <Eligible />,
  play: interaction('.designed article button', 'hover'),
}

export const Focus = {
  render: () => <Eligible />,
  play: interaction('.designed article button', 'focus'),
}
