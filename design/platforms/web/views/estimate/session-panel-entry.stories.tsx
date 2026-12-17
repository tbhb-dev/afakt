import React from 'react'
import { Examples } from '../capability-examples'
import { EstimateSessionPanelEntry } from './session-panel-entry'
import { EstimateDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Estimate/Session panel entry',
  component: EstimateSessionPanelEntry,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="estimate" view="session-panel-entry" states={['Proposed', 'Replaced']}
    View={EstimateSessionPanelEntry} Detail={EstimateDetail} />
)
