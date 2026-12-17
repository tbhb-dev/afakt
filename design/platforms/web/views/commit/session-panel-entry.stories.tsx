import React from 'react'
import { CommitSessionPanelEntry } from './session-panel-entry'
import { RecordExamples } from '../record-examples'

export default {
  title: 'Platforms/Web/Views/Commit/Session panel entry',
  component: CommitSessionPanelEntry,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <RecordExamples object="commit" layout="session-panel-entry" View={CommitSessionPanelEntry} />
)
