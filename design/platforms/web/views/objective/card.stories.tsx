import React from 'react'
import { PlanningExamples } from '../planning-examples'
import { ObjectiveCard } from './card'
import { ObjectiveDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Objective/Card',
  component: ObjectiveCard,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <PlanningExamples object="objective" view="card" View={ObjectiveCard} Detail={ObjectiveDetail} />
)
