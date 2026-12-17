import React from 'react'
import { ConfigurationSessionPanelEntry } from './session-panel-entry'
import { RecordExamples } from '../record-examples'

export default {
  title: 'Platforms/Web/Views/Configuration/Session panel entry',
  component: ConfigurationSessionPanelEntry,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <RecordExamples object="configuration" layout="session-panel-entry" View={ConfigurationSessionPanelEntry} />
)
