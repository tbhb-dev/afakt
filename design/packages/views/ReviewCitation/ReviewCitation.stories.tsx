import React from 'react'
import { DeliveryExamplesDeliveryExamples as DeliveryExamples } from '@afakt/fixtures'
import { ReviewCitation } from './ReviewCitation'
import { ReviewDetail } from '../ReviewDetail/ReviewDetail'

export default {
  title: 'Platforms/Web/Views/Review/Citation',
  component: ReviewCitation,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <DeliveryExamples object="review" view="citation" View={ReviewCitation} Detail={ReviewDetail} />
)
