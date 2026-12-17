import React from 'react'
import { PlanningExamples } from '../planning-examples'
import { MilestoneSessionPanelEntry } from './session-panel-entry'
import { MilestoneDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Milestone/Session panel entry',
  component: MilestoneSessionPanelEntry,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <PlanningExamples object="milestone" view="session-panel-entry" View={MilestoneSessionPanelEntry} Detail={MilestoneDetail} />
)
