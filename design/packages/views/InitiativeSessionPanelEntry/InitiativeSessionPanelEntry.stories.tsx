import React from 'react'
import { CapabilityExamplesExamples as Examples } from '@afakt/fixtures'
import { InitiativeSessionPanelEntry } from './InitiativeSessionPanelEntry'
import { InitiativeDetail } from '../InitiativeDetail/InitiativeDetail'

export default {
  title: 'Platforms/Web/Views/Initiative/Session panel entry',
  component: InitiativeSessionPanelEntry,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="initiative" view="session-panel-entry" states={['Proposed', 'Achieved']}
    View={InitiativeSessionPanelEntry} Detail={InitiativeDetail} />
)
