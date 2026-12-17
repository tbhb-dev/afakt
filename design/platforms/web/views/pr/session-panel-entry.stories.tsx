import React from 'react'
import { DeliveryExamples } from '../delivery-examples'
import { PRSessionPanelEntry } from './session-panel-entry'
import { PRDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/PR/Session panel entry',
  component: PRSessionPanelEntry,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <DeliveryExamples object="pr" view="session-panel-entry" View={PRSessionPanelEntry} Detail={PRDetail} />
)
