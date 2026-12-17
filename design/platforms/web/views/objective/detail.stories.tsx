import React from 'react'
import { PlanningExamples } from '../planning-examples'
import { ObjectiveDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Objective/Detail',
  component: ObjectiveDetail,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <PlanningExamples object="objective" view="detail" View={ObjectiveDetail} Detail={ObjectiveDetail} />
)
