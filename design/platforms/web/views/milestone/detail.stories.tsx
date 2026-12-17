import React from 'react'
import { PlanningExamples } from '../planning-examples'
import { MilestoneDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Milestone/Detail',
  component: MilestoneDetail,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <PlanningExamples object="milestone" view="detail" View={MilestoneDetail} Detail={MilestoneDetail} />
)
