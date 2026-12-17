import React from 'react'
import { Examples } from '../capability-examples'
import { IncidentCard } from './card'
import { IncidentDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Incident/Card',
  component: IncidentCard,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="incident" view="card" states={['Open', 'Closed']}
    View={IncidentCard} Detail={IncidentDetail} />
)
