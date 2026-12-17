import React from 'react'
import { Examples } from '../capability-examples'
import { HostDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Host/Detail',
  component: HostDetail,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="host" view="detail" states={['Available', 'Retired']}
    View={HostDetail} Detail={HostDetail} />
)
