import React from 'react'
import { PlanningExamplesPlanningExamples as PlanningExamples } from '@afakt/fixtures'
import { MilestoneCitation } from './MilestoneCitation'
import { MilestoneDetail } from '../MilestoneDetail/MilestoneDetail'

export default {
  title: 'Platforms/Web/Views/Milestone/Citation',
  component: MilestoneCitation,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <PlanningExamples object="milestone" view="citation" View={MilestoneCitation} Detail={MilestoneDetail} />
)
