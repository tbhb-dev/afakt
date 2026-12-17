import React from 'react'
import { DeliveryExamplesDeliveryExamples as DeliveryExamples } from '@afakt/fixtures'
import { PRSessionPanelEntry } from './PrSessionPanelEntry'
import { PRDetail } from '../PrDetail/PrDetail'

export default {
  title: 'Platforms/Web/Views/PR/Session panel entry',
  component: PRSessionPanelEntry,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <DeliveryExamples object="pr" view="session-panel-entry" View={PRSessionPanelEntry} Detail={PRDetail} />
)
