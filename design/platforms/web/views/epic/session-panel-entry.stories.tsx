import React from 'react'
import { Examples } from '../capability-examples'
import { EpicSessionPanelEntry } from './session-panel-entry'
import { EpicDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Epic/Session panel entry',
  component: EpicSessionPanelEntry,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="epic" view="session-panel-entry" states={['Planned', 'Accepted']}
    View={EpicSessionPanelEntry} Detail={EpicDetail} />
)
