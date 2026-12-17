import React from 'react'
import { PlanningExamplesPlanningExamples as PlanningExamples } from '@afakt/fixtures'
import { PlanListRow } from './PlanListRow'
import { PlanDetail } from '../PlanDetail/PlanDetail'

export default {
  title: 'Platforms/Web/Views/Plan/List row',
  component: PlanListRow,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <PlanningExamples object="plan" view="list-row" View={PlanListRow} Detail={PlanDetail} />
)
