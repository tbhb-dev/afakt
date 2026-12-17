import React from 'react'
import { DeliveryExamplesDeliveryExamples as DeliveryExamples } from '@afakt/fixtures'
import { ReviewCard } from './ReviewCard'
import { ReviewDetail } from '../ReviewDetail/ReviewDetail'

export default {
  title: 'Platforms/Web/Views/Review/Card',
  component: ReviewCard,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <DeliveryExamples object="review" view="card" View={ReviewCard} Detail={ReviewDetail} />
)
