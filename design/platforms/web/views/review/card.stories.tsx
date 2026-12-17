import React from 'react'
import { DeliveryExamples } from '../delivery-examples'
import { ReviewCard } from './card'
import { ReviewDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Review/Card',
  component: ReviewCard,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <DeliveryExamples object="review" view="card" View={ReviewCard} Detail={ReviewDetail} />
)
