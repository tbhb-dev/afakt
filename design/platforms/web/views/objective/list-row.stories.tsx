import React from 'react'
import { PlanningExamples } from '../planning-examples'
import { ObjectiveListRow } from './list-row'
import { ObjectiveDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Objective/List row',
  component: ObjectiveListRow,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <PlanningExamples object="objective" view="list-row" View={ObjectiveListRow} Detail={ObjectiveDetail} />
)
