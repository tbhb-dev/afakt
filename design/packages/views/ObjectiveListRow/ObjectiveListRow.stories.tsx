import React from 'react'
import { PlanningExamplesPlanningExamples as PlanningExamples } from '@afakt/fixtures'
import { ObjectiveListRow } from './ObjectiveListRow'
import { ObjectiveDetail } from '../ObjectiveDetail/ObjectiveDetail'

export default {
  title: 'Platforms/Web/Views/Objective/List row',
  component: ObjectiveListRow,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <PlanningExamples object="objective" view="list-row" View={ObjectiveListRow} Detail={ObjectiveDetail} />
)
