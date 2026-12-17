import React from 'react'
import { ApprovalSessionPanelEntry } from './session-panel-entry'
import { Examples } from '../object-examples'

export default {
  title: 'Platforms/Web/Views/Approval/Session panel entry',
  component: ApprovalSessionPanelEntry,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="approval" layout="session-panel-entry" View={ApprovalSessionPanelEntry} />
)
