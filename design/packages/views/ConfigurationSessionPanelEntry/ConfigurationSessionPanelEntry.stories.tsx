import React from 'react'
import { ConfigurationSessionPanelEntry } from './ConfigurationSessionPanelEntry'
import { RecordExamplesRecordExamples as RecordExamples } from '@afakt/fixtures'

export default {
  title: 'Platforms/Web/Views/Configuration/Session panel entry',
  component: ConfigurationSessionPanelEntry,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <RecordExamples object="configuration" layout="session-panel-entry" View={ConfigurationSessionPanelEntry} />
)
