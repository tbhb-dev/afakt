import React from 'react'
import { DeliveryExamples } from '../delivery-examples'
import { ProblemCitation } from './citation'
import { ProblemDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Problem/Citation',
  component: ProblemCitation,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <DeliveryExamples object="problem" view="citation" View={ProblemCitation} Detail={ProblemDetail} />
)
