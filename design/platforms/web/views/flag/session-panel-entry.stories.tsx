import React from 'react'
import { Examples } from '../capability-examples'
import { FlagSessionPanelEntry } from './session-panel-entry'
import { FlagDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Flag/Session panel entry',
  component: FlagSessionPanelEntry,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="flag" view="session-panel-entry" states={['Off', 'Retired']}
    View={FlagSessionPanelEntry} Detail={FlagDetail} />
)
