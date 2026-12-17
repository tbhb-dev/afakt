import React from 'react'
import { ChangeSessionPanelEntry } from './session-panel-entry'
import { Examples } from '../object-examples'

export default {
  title: 'Platforms/Web/Views/Change/Session panel entry',
  component: ChangeSessionPanelEntry,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="change" layout="session-panel-entry" View={ChangeSessionPanelEntry} />
)
