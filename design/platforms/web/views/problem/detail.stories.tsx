import React from 'react'
import { DeliveryExamples } from '../delivery-examples'
import { ProblemDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Problem/Detail',
  component: ProblemDetail,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <DeliveryExamples object="problem" view="detail" View={ProblemDetail} Detail={ProblemDetail} />
)
