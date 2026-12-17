import React from 'react'
import { PlanningExamplesPlanningExamples as PlanningExamples } from '@afakt/fixtures'
import { MilestoneListRow } from './MilestoneListRow'
import { MilestoneDetail } from '../MilestoneDetail/MilestoneDetail'

export default {
  title: 'Platforms/Web/Views/Milestone/List row',
  component: MilestoneListRow,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <PlanningExamples object="milestone" view="list-row" View={MilestoneListRow} Detail={MilestoneDetail} />
)
