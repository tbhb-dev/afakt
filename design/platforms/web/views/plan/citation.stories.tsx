import React from 'react'
import { PlanningExamples } from '../planning-examples'
import { PlanCitation } from './citation'
import { PlanDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Plan/Citation',
  component: PlanCitation,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <PlanningExamples object="plan" view="citation" View={PlanCitation} Detail={PlanDetail} />
)
