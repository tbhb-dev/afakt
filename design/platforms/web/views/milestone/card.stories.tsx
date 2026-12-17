import React from 'react'
import { PlanningExamples } from '../planning-examples'
import { MilestoneCard } from './card'
import { MilestoneDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Milestone/Card',
  component: MilestoneCard,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <PlanningExamples object="milestone" view="card" View={MilestoneCard} Detail={MilestoneDetail} />
)
