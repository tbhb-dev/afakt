import React from 'react'
import { CapabilityExamplesExamples as Examples } from '@afakt/fixtures'
import { IncidentListRow } from './IncidentListRow'
import { IncidentDetail } from '../IncidentDetail/IncidentDetail'

export default {
  title: 'Platforms/Web/Views/Incident/List row',
  component: IncidentListRow,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="incident" view="list-row" states={['Open', 'Closed']}
    View={IncidentListRow} Detail={IncidentDetail} />
)
