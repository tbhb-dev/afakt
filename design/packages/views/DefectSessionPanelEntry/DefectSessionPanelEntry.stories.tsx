import React from 'react'
import { DefectSessionPanelEntry } from './DefectSessionPanelEntry'
import { RecordExamplesRecordExamples as RecordExamples } from '@afakt/fixtures'

export default {
  title: 'Platforms/Web/Views/Defect/Session panel entry',
  component: DefectSessionPanelEntry,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <RecordExamples object="defect" layout="session-panel-entry" View={DefectSessionPanelEntry} />
)
