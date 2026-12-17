import React from 'react'
import { CheckRunSessionPanelEntry } from './session-panel-entry'
import { Examples } from '../object-examples'

export default {
  title: 'Platforms/Web/Views/Check run/Session panel entry',
  component: CheckRunSessionPanelEntry,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="check-run" layout="session-panel-entry" View={CheckRunSessionPanelEntry} />
)
