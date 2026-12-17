import React from 'react'
import { PlanningExamples } from '../planning-examples'
import { PlanListRow } from './list-row'
import { PlanDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Plan/List row',
  component: PlanListRow,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <PlanningExamples object="plan" view="list-row" View={PlanListRow} Detail={PlanDetail} />
)
