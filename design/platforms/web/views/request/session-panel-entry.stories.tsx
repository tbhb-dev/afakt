import React from 'react'
import { DeliveryExamples } from '../delivery-examples'
import { RequestSessionPanelEntry } from './session-panel-entry'
import { RequestDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Request/Session panel entry',
  component: RequestSessionPanelEntry,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <DeliveryExamples object="request" view="session-panel-entry" View={RequestSessionPanelEntry} Detail={RequestDetail} />
)
