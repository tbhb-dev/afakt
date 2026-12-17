import React from 'react'
import { CycleSessionPanelEntry } from './session-panel-entry'
import { RecordExamples } from '../record-examples'

export default {
  title: 'Platforms/Web/Views/Cycle/Session panel entry',
  component: CycleSessionPanelEntry,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <RecordExamples object="cycle" layout="session-panel-entry" View={CycleSessionPanelEntry} />
)
