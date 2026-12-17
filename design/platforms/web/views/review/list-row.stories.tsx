import React from 'react'
import { DeliveryExamples } from '../delivery-examples'
import { ReviewListRow } from './list-row'
import { ReviewDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Review/List row',
  component: ReviewListRow,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <DeliveryExamples object="review" view="list-row" View={ReviewListRow} Detail={ReviewDetail} />
)
