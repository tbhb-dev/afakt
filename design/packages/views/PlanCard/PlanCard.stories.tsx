import React from 'react'
import { PlanningExamplesPlanningExamples as PlanningExamples } from '@afakt/fixtures'
import { PlanCard } from './PlanCard'
import { PlanDetail } from '../PlanDetail/PlanDetail'

export default {
  title: 'Platforms/Web/Views/Plan/Card',
  component: PlanCard,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <PlanningExamples object="plan" view="card" View={PlanCard} Detail={PlanDetail} />
)
