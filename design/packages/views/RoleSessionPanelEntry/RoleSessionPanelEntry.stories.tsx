import React from 'react'
import { DeliveryExamplesDeliveryExamples as DeliveryExamples } from '@afakt/fixtures'
import { RoleSessionPanelEntry } from './RoleSessionPanelEntry'
import { RoleDetail } from '../RoleDetail/RoleDetail'

export default {
  title: 'Platforms/Web/Views/Role/Session panel entry',
  component: RoleSessionPanelEntry,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <DeliveryExamples object="role" view="session-panel-entry" View={RoleSessionPanelEntry} Detail={RoleDetail} />
)
