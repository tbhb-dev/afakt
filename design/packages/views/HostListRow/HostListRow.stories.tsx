import React from 'react'
import { CapabilityExamplesExamples as Examples } from '@afakt/fixtures'
import { HostListRow } from './HostListRow'
import { HostDetail } from '../HostDetail/HostDetail'

export default {
  title: 'Platforms/Web/Views/Host/List row',
  component: HostListRow,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="host" view="list-row" states={['Available', 'Retired']}
    View={HostListRow} Detail={HostDetail} />
)
