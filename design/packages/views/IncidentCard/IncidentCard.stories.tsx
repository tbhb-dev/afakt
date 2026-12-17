import React from 'react'
import { CapabilityExamplesExamples as Examples } from '@afakt/fixtures'
import { IncidentCard } from './IncidentCard'
import { IncidentDetail } from '../IncidentDetail/IncidentDetail'

export default {
  title: 'Platforms/Web/Views/Incident/Card',
  component: IncidentCard,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="incident" view="card" states={['Open', 'Closed']}
    View={IncidentCard} Detail={IncidentDetail} />
)
