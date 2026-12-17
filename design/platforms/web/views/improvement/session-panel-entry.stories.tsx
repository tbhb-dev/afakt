import React from 'react'
import { Examples } from '../capability-examples'
import { ImprovementSessionPanelEntry } from './session-panel-entry'
import { ImprovementDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Improvement/Session panel entry',
  component: ImprovementSessionPanelEntry,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="improvement" view="session-panel-entry" states={['Nominated', 'Verified']}
    View={ImprovementSessionPanelEntry} Detail={ImprovementDetail} />
)
