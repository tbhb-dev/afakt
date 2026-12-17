import React from 'react'
import { DeliveryExamples } from '../delivery-examples'
import { RepositorySessionPanelEntry } from './session-panel-entry'
import { RepositoryDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Repository/Session panel entry',
  component: RepositorySessionPanelEntry,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <DeliveryExamples object="repository" view="session-panel-entry" View={RepositorySessionPanelEntry} Detail={RepositoryDetail} />
)
