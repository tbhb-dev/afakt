import React from 'react'
import { PlanningExamples } from '../planning-examples'
import { ObjectiveCitation } from './citation'
import { ObjectiveDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Objective/Citation',
  component: ObjectiveCitation,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <PlanningExamples object="objective" view="citation" View={ObjectiveCitation} Detail={ObjectiveDetail} />
)
