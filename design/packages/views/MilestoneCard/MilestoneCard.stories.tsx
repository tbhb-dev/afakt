import React from 'react'
import { PlanningExamplesPlanningExamples as PlanningExamples } from '@afakt/fixtures'
import { MilestoneCard } from './MilestoneCard'
import { MilestoneDetail } from '../MilestoneDetail/MilestoneDetail'

export default {
  title: 'Platforms/Web/Views/Milestone/Card',
  component: MilestoneCard,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <PlanningExamples object="milestone" view="card" View={MilestoneCard} Detail={MilestoneDetail} />
)
