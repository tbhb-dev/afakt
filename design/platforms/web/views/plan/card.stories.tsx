import React from 'react'
import { PlanningExamples } from '../planning-examples'
import { PlanCard } from './card'
import { PlanDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Plan/Card',
  component: PlanCard,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <PlanningExamples object="plan" view="card" View={PlanCard} Detail={PlanDetail} />
)
