import React from 'react'
import { PlanningExamplesPlanningExamples as PlanningExamples } from '@afakt/fixtures'
import { PlanSessionPanelEntry } from './PlanSessionPanelEntry'
import { PlanDetail } from '../PlanDetail/PlanDetail'

export default {
  title: 'Platforms/Web/Views/Plan/Session panel entry',
  component: PlanSessionPanelEntry,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <PlanningExamples object="plan" view="session-panel-entry" View={PlanSessionPanelEntry} Detail={PlanDetail} />
)
