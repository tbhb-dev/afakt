import React from 'react'
import { CapabilityExamplesExamples as Examples } from '@afakt/fixtures'
import { IncidentDetail } from './IncidentDetail'

export default {
  title: 'Platforms/Web/Views/Incident/Detail',
  component: IncidentDetail,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="incident" view="detail" states={['Open', 'Closed']}
    View={IncidentDetail} Detail={IncidentDetail} />
)
