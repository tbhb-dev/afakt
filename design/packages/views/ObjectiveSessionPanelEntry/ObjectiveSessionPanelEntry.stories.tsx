import React from 'react'
import { PlanningExamplesPlanningExamples as PlanningExamples } from '@afakt/fixtures'
import { ObjectiveSessionPanelEntry } from './ObjectiveSessionPanelEntry'
import { ObjectiveDetail } from '../ObjectiveDetail/ObjectiveDetail'

export default {
  title: 'Platforms/Web/Views/Objective/Session panel entry',
  component: ObjectiveSessionPanelEntry,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <PlanningExamples object="objective" view="session-panel-entry" View={ObjectiveSessionPanelEntry} Detail={ObjectiveDetail} />
)
