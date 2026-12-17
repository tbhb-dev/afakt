import React from 'react'
import { PlanningExamplesPlanningExamples as PlanningExamples } from '@afakt/fixtures'
import { PolicySessionPanelEntry } from './PolicySessionPanelEntry'
import { PolicyDetail } from '../PolicyDetail/PolicyDetail'

export default {
  title: 'Platforms/Web/Views/Policy/Session panel entry',
  component: PolicySessionPanelEntry,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <PlanningExamples object="policy" view="session-panel-entry" View={PolicySessionPanelEntry} Detail={PolicyDetail} />
)
