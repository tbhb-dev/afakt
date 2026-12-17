import React from 'react'
import { DeliveryExamplesDeliveryExamples as DeliveryExamples } from '@afakt/fixtures'
import { RequestSessionPanelEntry } from './RequestSessionPanelEntry'
import { RequestDetail } from '../RequestDetail/RequestDetail'

export default {
  title: 'Platforms/Web/Views/Request/Session panel entry',
  component: RequestSessionPanelEntry,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <DeliveryExamples object="request" view="session-panel-entry" View={RequestSessionPanelEntry} Detail={RequestDetail} />
)
