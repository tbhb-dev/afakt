import { interaction } from '@afakt/fixtures'
import { SbC24ComponentGapsRelease as release } from '@afakt/fixtures'
import { Example } from '@afakt/fixtures'
import React from 'react'
import { Decide } from './Decide'

export default { title: 'Components/Decide', component: Decide }
export const Default = () => (
  <div className="designed">
    <Decide />
    <Decide blocked />
  </div>
)
export const Rejected = () => (
  <div className="designed">
    <Decide reject receipt="Rejected" />
  </div>
)

export const Eligible = () => <Example><Decide /></Example>
export const Unavailable = () => <Example><Decide blocked /></Example>
export const LongText = () => <Example><Decide scope={release} /></Example>
export const Submitting = () => <Example><Decide receipt="Submitting" /></Example>
export const Accepted = () => <Example><Decide receipt="Accepted" /></Example>
export const Executing = () => <Example><Decide receipt="Executing" /></Example>
export const Verified = () => <Example><Decide receipt="Verified" /></Example>
export const Undone = () => <Example><Decide receipt="Undone" /></Example>
export const Expired = () => <Example><Decide receipt="Expired" /></Example>

export const Hover = {
  render: () => <Eligible />,
  play: interaction('.designed article button', 'hover'),
}

export const Focus = {
  render: () => <Eligible />,
  play: interaction('.designed article button', 'focus'),
}
