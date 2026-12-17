import React from 'react'
import { CapabilityExamplesExamples as Examples } from '@afakt/fixtures'
import { HostDetail } from './HostDetail'

export default {
  title: 'Platforms/Web/Views/Host/Detail',
  component: HostDetail,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="host" view="detail" states={['Available', 'Retired']}
    View={HostDetail} Detail={HostDetail} />
)
