import React from 'react'
import { PlanningExamples } from '../planning-examples'
import { ObjectiveSessionPanelEntry } from './session-panel-entry'
import { ObjectiveDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Objective/Session panel entry',
  component: ObjectiveSessionPanelEntry,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <PlanningExamples object="objective" view="session-panel-entry" View={ObjectiveSessionPanelEntry} Detail={ObjectiveDetail} />
)
