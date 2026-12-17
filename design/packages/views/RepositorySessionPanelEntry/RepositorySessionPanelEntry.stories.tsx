import React from 'react'
import { DeliveryExamplesDeliveryExamples as DeliveryExamples } from '@afakt/fixtures'
import { RepositorySessionPanelEntry } from './RepositorySessionPanelEntry'
import { RepositoryDetail } from '../RepositoryDetail/RepositoryDetail'

export default {
  title: 'Platforms/Web/Views/Repository/Session panel entry',
  component: RepositorySessionPanelEntry,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <DeliveryExamples object="repository" view="session-panel-entry" View={RepositorySessionPanelEntry} Detail={RepositoryDetail} />
)
