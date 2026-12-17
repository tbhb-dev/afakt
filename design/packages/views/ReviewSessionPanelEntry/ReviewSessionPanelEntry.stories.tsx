import React from 'react'
import { DeliveryExamplesDeliveryExamples as DeliveryExamples } from '@afakt/fixtures'
import { ReviewSessionPanelEntry } from './ReviewSessionPanelEntry'
import { ReviewDetail } from '../ReviewDetail/ReviewDetail'

export default {
  title: 'Platforms/Web/Views/Review/Session panel entry',
  component: ReviewSessionPanelEntry,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <DeliveryExamples object="review" view="session-panel-entry" View={ReviewSessionPanelEntry} Detail={ReviewDetail} />
)
