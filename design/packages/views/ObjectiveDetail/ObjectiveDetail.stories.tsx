import React from 'react'
import { PlanningExamplesPlanningExamples as PlanningExamples } from '@afakt/fixtures'
import { ObjectiveDetail } from './ObjectiveDetail'

export default {
  title: 'Platforms/Web/Views/Objective/Detail',
  component: ObjectiveDetail,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <PlanningExamples object="objective" view="detail" View={ObjectiveDetail} Detail={ObjectiveDetail} />
)
