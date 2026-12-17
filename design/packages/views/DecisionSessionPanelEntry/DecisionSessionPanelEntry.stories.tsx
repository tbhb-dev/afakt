import React from 'react'
import { DecisionSessionPanelEntry } from './DecisionSessionPanelEntry'
import { RecordExamplesRecordExamples as RecordExamples } from '@afakt/fixtures'

export default {
  title: 'Platforms/Web/Views/Decision/Session panel entry',
  component: DecisionSessionPanelEntry,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <RecordExamples object="decision" layout="session-panel-entry" View={DecisionSessionPanelEntry} />
)
