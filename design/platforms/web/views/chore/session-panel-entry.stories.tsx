import React from 'react'
import { ChoreSessionPanelEntry } from './session-panel-entry'
import { Examples } from '../object-examples'

export default {
  title: 'Platforms/Web/Views/Chore/Session panel entry',
  component: ChoreSessionPanelEntry,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="chore" layout="session-panel-entry" View={ChoreSessionPanelEntry} />
)
