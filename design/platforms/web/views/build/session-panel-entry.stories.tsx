import React from 'react'
import { BuildSessionPanelEntry } from './session-panel-entry'
import { Examples } from '../object-examples'

export default {
  title: 'Platforms/Web/Views/Build/Session panel entry',
  component: BuildSessionPanelEntry,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="build" layout="session-panel-entry" View={BuildSessionPanelEntry} />
)
