import React from 'react'
import { Examples } from '../capability-examples'
import { IncidentCitation } from './citation'
import { IncidentDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Incident/Citation',
  component: IncidentCitation,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="incident" view="citation" states={['Open', 'Closed']}
    View={IncidentCitation} Detail={IncidentDetail} />
)
