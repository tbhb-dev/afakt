import React from 'react'
import { CapabilityExamplesExamples as Examples } from '@afakt/fixtures'
import { EpicSessionPanelEntry } from './EpicSessionPanelEntry'
import { EpicDetail } from '../EpicDetail/EpicDetail'

export default {
  title: 'Platforms/Web/Views/Epic/Session panel entry',
  component: EpicSessionPanelEntry,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="epic" view="session-panel-entry" states={['Planned', 'Accepted']}
    View={EpicSessionPanelEntry} Detail={EpicDetail} />
)
