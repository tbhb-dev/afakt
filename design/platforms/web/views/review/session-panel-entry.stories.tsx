import React from 'react'
import { DeliveryExamples } from '../delivery-examples'
import { ReviewSessionPanelEntry } from './session-panel-entry'
import { ReviewDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Review/Session panel entry',
  component: ReviewSessionPanelEntry,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <DeliveryExamples object="review" view="session-panel-entry" View={ReviewSessionPanelEntry} Detail={ReviewDetail} />
)
