import React from 'react'
import { Examples } from '../capability-examples'
import { HostSessionPanelEntry } from './session-panel-entry'
import { HostDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Host/Session panel entry',
  component: HostSessionPanelEntry,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="host" view="session-panel-entry" states={['Available', 'Retired']}
    View={HostSessionPanelEntry} Detail={HostDetail} />
)
