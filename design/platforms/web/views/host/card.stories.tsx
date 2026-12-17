import React from 'react'
import { Examples } from '../capability-examples'
import { HostCard } from './card'
import { HostDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Host/Card',
  component: HostCard,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="host" view="card" states={['Available', 'Retired']}
    View={HostCard} Detail={HostDetail} />
)
