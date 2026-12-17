import React from 'react'
import { PlanningExamples } from '../planning-examples'
import { MilestoneCitation } from './citation'
import { MilestoneDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Milestone/Citation',
  component: MilestoneCitation,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <PlanningExamples object="milestone" view="citation" View={MilestoneCitation} Detail={MilestoneDetail} />
)
