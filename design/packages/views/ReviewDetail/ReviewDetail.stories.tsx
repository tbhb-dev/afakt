import React from 'react'
import { DeliveryExamplesDeliveryExamples as DeliveryExamples } from '@afakt/fixtures'
import { ReviewDetail } from './ReviewDetail'

export default {
  title: 'Platforms/Web/Views/Review/Detail',
  component: ReviewDetail,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <DeliveryExamples object="review" view="detail" View={ReviewDetail} Detail={ReviewDetail} />
)
