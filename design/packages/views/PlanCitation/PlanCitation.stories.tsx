import React from 'react'
import { PlanningExamplesPlanningExamples as PlanningExamples } from '@afakt/fixtures'
import { PlanCitation } from './PlanCitation'
import { PlanDetail } from '../PlanDetail/PlanDetail'

export default {
  title: 'Platforms/Web/Views/Plan/Citation',
  component: PlanCitation,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <PlanningExamples object="plan" view="citation" View={PlanCitation} Detail={PlanDetail} />
)
