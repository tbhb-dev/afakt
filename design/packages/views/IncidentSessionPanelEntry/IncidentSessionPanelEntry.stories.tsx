import React from 'react'
import { CapabilityExamplesExamples as Examples } from '@afakt/fixtures'
import { IncidentSessionPanelEntry } from './IncidentSessionPanelEntry'
import { IncidentDetail } from '../IncidentDetail/IncidentDetail'

export default {
  title: 'Platforms/Web/Views/Incident/Session panel entry',
  component: IncidentSessionPanelEntry,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="incident" view="session-panel-entry" states={['Open', 'Closed']}
    View={IncidentSessionPanelEntry} Detail={IncidentDetail} />
)
