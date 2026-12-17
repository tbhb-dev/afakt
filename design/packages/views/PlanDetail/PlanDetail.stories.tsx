import React from 'react'
import { PlanningExamplesPlanningExamples as PlanningExamples } from '@afakt/fixtures'
import { PlanDetail } from './PlanDetail'

export default {
  title: 'Platforms/Web/Views/Plan/Detail',
  component: PlanDetail,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <PlanningExamples object="plan" view="detail" View={PlanDetail} Detail={PlanDetail} />
)
