import React from 'react'
import { PlanningExamples } from '../planning-examples'
import { PolicySessionPanelEntry } from './session-panel-entry'
import { PolicyDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Policy/Session panel entry',
  component: PolicySessionPanelEntry,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <PlanningExamples object="policy" view="session-panel-entry" View={PolicySessionPanelEntry} Detail={PolicyDetail} />
)
