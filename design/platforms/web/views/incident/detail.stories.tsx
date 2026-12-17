import React from 'react'
import { Examples } from '../capability-examples'
import { IncidentDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Incident/Detail',
  component: IncidentDetail,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="incident" view="detail" states={['Open', 'Closed']}
    View={IncidentDetail} Detail={IncidentDetail} />
)
