import React from 'react'
import { Examples } from '../capability-examples'
import { IncidentSessionPanelEntry } from './session-panel-entry'
import { IncidentDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Incident/Session panel entry',
  component: IncidentSessionPanelEntry,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="incident" view="session-panel-entry" states={['Open', 'Closed']}
    View={IncidentSessionPanelEntry} Detail={IncidentDetail} />
)
