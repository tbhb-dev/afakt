import React from 'react'
import { EnvironmentSessionPanelEntry } from './EnvironmentSessionPanelEntry'
import { RecordExamplesRecordExamples as RecordExamples } from '@afakt/fixtures'

export default {
  title: 'Platforms/Web/Views/Environment/Session panel entry',
  component: EnvironmentSessionPanelEntry,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <RecordExamples object="environment" layout="session-panel-entry" View={EnvironmentSessionPanelEntry} />
)
