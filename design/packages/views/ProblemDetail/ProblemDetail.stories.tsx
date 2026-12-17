import React from 'react'
import { DeliveryExamplesDeliveryExamples as DeliveryExamples } from '@afakt/fixtures'
import { ProblemDetail } from './ProblemDetail'

export default {
  title: 'Platforms/Web/Views/Problem/Detail',
  component: ProblemDetail,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <DeliveryExamples object="problem" view="detail" View={ProblemDetail} Detail={ProblemDetail} />
)
