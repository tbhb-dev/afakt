import React from 'react'
import { Examples } from '../capability-examples'
import { IncidentListRow } from './list-row'
import { IncidentDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Incident/List row',
  component: IncidentListRow,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="incident" view="list-row" states={['Open', 'Closed']}
    View={IncidentListRow} Detail={IncidentDetail} />
)
