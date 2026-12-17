import React from 'react'
import { DeliveryExamples } from '../delivery-examples'
import { ReviewDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Review/Detail',
  component: ReviewDetail,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <DeliveryExamples object="review" view="detail" View={ReviewDetail} Detail={ReviewDetail} />
)
