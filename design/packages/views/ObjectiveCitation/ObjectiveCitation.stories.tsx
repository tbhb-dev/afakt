import React from 'react'
import { PlanningExamplesPlanningExamples as PlanningExamples } from '@afakt/fixtures'
import { ObjectiveCitation } from './ObjectiveCitation'
import { ObjectiveDetail } from '../ObjectiveDetail/ObjectiveDetail'

export default {
  title: 'Platforms/Web/Views/Objective/Citation',
  component: ObjectiveCitation,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <PlanningExamples object="objective" view="citation" View={ObjectiveCitation} Detail={ObjectiveDetail} />
)
