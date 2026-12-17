import React from 'react'
import { PlanningExamplesPlanningExamples as PlanningExamples } from '@afakt/fixtures'
import { KeyResultSessionPanelEntry } from './KeyResultSessionPanelEntry'
import { KeyResultDetail } from '../KeyResultDetail/KeyResultDetail'

export default {
  title: 'Platforms/Web/Views/Key result/Session panel entry',
  component: KeyResultSessionPanelEntry,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <PlanningExamples object="key-result" view="session-panel-entry" View={KeyResultSessionPanelEntry} Detail={KeyResultDetail} />
)
