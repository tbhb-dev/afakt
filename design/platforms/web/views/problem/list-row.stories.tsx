import React from 'react'
import { DeliveryExamples } from '../delivery-examples'
import { ProblemListRow } from './list-row'
import { ProblemDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Problem/List row',
  component: ProblemListRow,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <DeliveryExamples object="problem" view="list-row" View={ProblemListRow} Detail={ProblemDetail} />
)
