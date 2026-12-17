import React from 'react'
import { PlanningExamples } from '../planning-examples'
import { PlanSessionPanelEntry } from './session-panel-entry'
import { PlanDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Plan/Session panel entry',
  component: PlanSessionPanelEntry,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <PlanningExamples object="plan" view="session-panel-entry" View={PlanSessionPanelEntry} Detail={PlanDetail} />
)
