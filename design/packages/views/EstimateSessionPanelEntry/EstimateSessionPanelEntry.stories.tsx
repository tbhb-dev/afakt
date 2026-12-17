import React from 'react'
import { CapabilityExamplesExamples as Examples } from '@afakt/fixtures'
import { EstimateSessionPanelEntry } from './EstimateSessionPanelEntry'
import { EstimateDetail } from '../EstimateDetail/EstimateDetail'

export default {
  title: 'Platforms/Web/Views/Estimate/Session panel entry',
  component: EstimateSessionPanelEntry,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="estimate" view="session-panel-entry" states={['Proposed', 'Replaced']}
    View={EstimateSessionPanelEntry} Detail={EstimateDetail} />
)
