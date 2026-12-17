import React from 'react'
import { Examples } from '../capability-examples'
import { InitiativeSessionPanelEntry } from './session-panel-entry'
import { InitiativeDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Initiative/Session panel entry',
  component: InitiativeSessionPanelEntry,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="initiative" view="session-panel-entry" states={['Proposed', 'Achieved']}
    View={InitiativeSessionPanelEntry} Detail={InitiativeDetail} />
)
