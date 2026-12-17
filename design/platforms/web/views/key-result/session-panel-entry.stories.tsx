import React from 'react'
import { PlanningExamples } from '../planning-examples'
import { KeyResultSessionPanelEntry } from './session-panel-entry'
import { KeyResultDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Key result/Session panel entry',
  component: KeyResultSessionPanelEntry,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <PlanningExamples object="key-result" view="session-panel-entry" View={KeyResultSessionPanelEntry} Detail={KeyResultDetail} />
)
