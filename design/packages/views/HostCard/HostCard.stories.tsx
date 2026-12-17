import React from 'react'
import { CapabilityExamplesExamples as Examples } from '@afakt/fixtures'
import { HostCard } from './HostCard'
import { HostDetail } from '../HostDetail/HostDetail'

export default {
  title: 'Platforms/Web/Views/Host/Card',
  component: HostCard,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="host" view="card" states={['Available', 'Retired']}
    View={HostCard} Detail={HostDetail} />
)
