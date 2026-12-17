import React from 'react'
import { DeliveryExamples } from '../delivery-examples'
import { RoleSessionPanelEntry } from './session-panel-entry'
import { RoleDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Role/Session panel entry',
  component: RoleSessionPanelEntry,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <DeliveryExamples object="role" view="session-panel-entry" View={RoleSessionPanelEntry} Detail={RoleDetail} />
)
