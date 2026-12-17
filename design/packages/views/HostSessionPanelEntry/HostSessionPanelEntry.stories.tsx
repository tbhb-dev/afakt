import React from 'react'
import { CapabilityExamplesExamples as Examples } from '@afakt/fixtures'
import { HostSessionPanelEntry } from './HostSessionPanelEntry'
import { HostDetail } from '../HostDetail/HostDetail'

export default {
  title: 'Platforms/Web/Views/Host/Session panel entry',
  component: HostSessionPanelEntry,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="host" view="session-panel-entry" states={['Available', 'Retired']}
    View={HostSessionPanelEntry} Detail={HostDetail} />
)
