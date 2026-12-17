import React from 'react'
import { DeliveryExamples } from '../delivery-examples'
import { ResearchSessionPanelEntry } from './session-panel-entry'
import { ResearchDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Research/Session panel entry',
  component: ResearchSessionPanelEntry,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <DeliveryExamples object="research" view="session-panel-entry" View={ResearchSessionPanelEntry} Detail={ResearchDetail} />
)
