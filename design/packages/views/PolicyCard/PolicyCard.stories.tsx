import React from 'react'
import { PlanningExamplesPlanningExamples as PlanningExamples } from '@afakt/fixtures'
import { PolicyCard } from './PolicyCard'
import { PolicyDetail } from '../PolicyDetail/PolicyDetail'

export default {
  title: 'Platforms/Web/Views/Policy/Card',
  component: PolicyCard,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <PlanningExamples object="policy" view="card" View={PolicyCard} Detail={PolicyDetail} />
)
