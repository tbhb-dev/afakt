import React from 'react'
import { PlanningExamplesPlanningExamples as PlanningExamples } from '@afakt/fixtures'
import { MilestoneSessionPanelEntry } from './MilestoneSessionPanelEntry'
import { MilestoneDetail } from '../MilestoneDetail/MilestoneDetail'

export default {
  title: 'Platforms/Web/Views/Milestone/Session panel entry',
  component: MilestoneSessionPanelEntry,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <PlanningExamples object="milestone" view="session-panel-entry" View={MilestoneSessionPanelEntry} Detail={MilestoneDetail} />
)
