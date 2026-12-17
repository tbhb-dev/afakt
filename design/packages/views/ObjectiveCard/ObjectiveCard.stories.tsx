import React from 'react'
import { PlanningExamplesPlanningExamples as PlanningExamples } from '@afakt/fixtures'
import { ObjectiveCard } from './ObjectiveCard'
import { ObjectiveDetail } from '../ObjectiveDetail/ObjectiveDetail'

export default {
  title: 'Platforms/Web/Views/Objective/Card',
  component: ObjectiveCard,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <PlanningExamples object="objective" view="card" View={ObjectiveCard} Detail={ObjectiveDetail} />
)
