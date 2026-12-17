import React from 'react'
import { DeliveryExamplesDeliveryExamples as DeliveryExamples } from '@afakt/fixtures'
import { ProblemListRow } from './ProblemListRow'
import { ProblemDetail } from '../ProblemDetail/ProblemDetail'

export default {
  title: 'Platforms/Web/Views/Problem/List row',
  component: ProblemListRow,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <DeliveryExamples object="problem" view="list-row" View={ProblemListRow} Detail={ProblemDetail} />
)
