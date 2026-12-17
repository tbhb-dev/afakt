import React from 'react'
import { DeliveryExamples } from '../delivery-examples'
import { ProblemCard } from './card'
import { ProblemDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Problem/Card',
  component: ProblemCard,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <DeliveryExamples object="problem" view="card" View={ProblemCard} Detail={ProblemDetail} />
)
