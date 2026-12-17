import React from 'react'
import { DeliveryExamplesDeliveryExamples as DeliveryExamples } from '@afakt/fixtures'
import { ProblemCard } from './ProblemCard'
import { ProblemDetail } from '../ProblemDetail/ProblemDetail'

export default {
  title: 'Platforms/Web/Views/Problem/Card',
  component: ProblemCard,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <DeliveryExamples object="problem" view="card" View={ProblemCard} Detail={ProblemDetail} />
)
