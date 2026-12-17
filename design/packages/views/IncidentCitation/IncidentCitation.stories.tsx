import React from 'react'
import { CapabilityExamplesExamples as Examples } from '@afakt/fixtures'
import { IncidentCitation } from './IncidentCitation'
import { IncidentDetail } from '../IncidentDetail/IncidentDetail'

export default {
  title: 'Platforms/Web/Views/Incident/Citation',
  component: IncidentCitation,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="incident" view="citation" states={['Open', 'Closed']}
    View={IncidentCitation} Detail={IncidentDetail} />
)
