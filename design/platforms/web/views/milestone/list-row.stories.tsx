import React from 'react'
import { PlanningExamples } from '../planning-examples'
import { MilestoneListRow } from './list-row'
import { MilestoneDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Milestone/List row',
  component: MilestoneListRow,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <PlanningExamples object="milestone" view="list-row" View={MilestoneListRow} Detail={MilestoneDetail} />
)
