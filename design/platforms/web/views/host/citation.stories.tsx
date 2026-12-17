import React from 'react'
import { Examples } from '../capability-examples'
import { HostCitation } from './citation'
import { HostDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Host/Citation',
  component: HostCitation,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="host" view="citation" states={['Available', 'Retired']}
    View={HostCitation} Detail={HostDetail} />
)
