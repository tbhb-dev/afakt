import React from 'react'
import { DeliveryExamplesDeliveryExamples as DeliveryExamples } from '@afakt/fixtures'
import { ReviewListRow } from './ReviewListRow'
import { ReviewDetail } from '../ReviewDetail/ReviewDetail'

export default {
  title: 'Platforms/Web/Views/Review/List row',
  component: ReviewListRow,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <DeliveryExamples object="review" view="list-row" View={ReviewListRow} Detail={ReviewDetail} />
)
