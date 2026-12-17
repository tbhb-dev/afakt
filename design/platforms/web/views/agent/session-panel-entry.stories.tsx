import React from 'react'
import { AgentSessionPanelEntry } from './session-panel-entry'
import { Examples } from '../object-examples'

export default {
  title: 'Platforms/Web/Views/Agent/Session panel entry',
  component: AgentSessionPanelEntry,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="agent" layout="session-panel-entry" View={AgentSessionPanelEntry} />
)
