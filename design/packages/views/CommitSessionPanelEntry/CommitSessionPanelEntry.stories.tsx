import React from 'react'
import { CommitSessionPanelEntry } from './CommitSessionPanelEntry'
import { RecordExamplesRecordExamples as RecordExamples } from '@afakt/fixtures'

export default {
  title: 'Platforms/Web/Views/Commit/Session panel entry',
  component: CommitSessionPanelEntry,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <RecordExamples object="commit" layout="session-panel-entry" View={CommitSessionPanelEntry} />
)
