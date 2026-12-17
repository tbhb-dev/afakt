import React from 'react'
import { CapabilityExamplesExamples as Examples } from '@afakt/fixtures'
import { HostCitation } from './HostCitation'
import { HostDetail } from '../HostDetail/HostDetail'

export default {
  title: 'Platforms/Web/Views/Host/Citation',
  component: HostCitation,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="host" view="citation" states={['Available', 'Retired']}
    View={HostCitation} Detail={HostDetail} />
)
