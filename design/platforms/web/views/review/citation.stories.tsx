import React from 'react'
import { DeliveryExamples } from '../delivery-examples'
import { ReviewCitation } from './citation'
import { ReviewDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Review/Citation',
  component: ReviewCitation,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <DeliveryExamples object="review" view="citation" View={ReviewCitation} Detail={ReviewDetail} />
)
