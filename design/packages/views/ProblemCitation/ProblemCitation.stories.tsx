import React from 'react'
import { DeliveryExamplesDeliveryExamples as DeliveryExamples } from '@afakt/fixtures'
import { ProblemCitation } from './ProblemCitation'
import { ProblemDetail } from '../ProblemDetail/ProblemDetail'

export default {
  title: 'Platforms/Web/Views/Problem/Citation',
  component: ProblemCitation,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <DeliveryExamples object="problem" view="citation" View={ProblemCitation} Detail={ProblemDetail} />
)
