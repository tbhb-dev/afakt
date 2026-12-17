import React from 'react'
import { CapabilityExamplesExamples as Examples } from '@afakt/fixtures'
import { ImprovementSessionPanelEntry } from './ImprovementSessionPanelEntry'
import { ImprovementDetail } from '../ImprovementDetail/ImprovementDetail'

export default {
  title: 'Platforms/Web/Views/Improvement/Session panel entry',
  component: ImprovementSessionPanelEntry,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="improvement" view="session-panel-entry" states={['Nominated', 'Verified']}
    View={ImprovementSessionPanelEntry} Detail={ImprovementDetail} />
)
