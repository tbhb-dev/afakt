import React from 'react'
import { PlanningExamplesPlanningExamples as PlanningExamples } from '@afakt/fixtures'
import { MilestoneDetail } from './MilestoneDetail'

export default {
  title: 'Platforms/Web/Views/Milestone/Detail',
  component: MilestoneDetail,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <PlanningExamples object="milestone" view="detail" View={MilestoneDetail} Detail={MilestoneDetail} />
)
