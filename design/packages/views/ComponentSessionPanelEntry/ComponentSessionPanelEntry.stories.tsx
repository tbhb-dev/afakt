import React from 'react'
import { ComponentSessionPanelEntry } from './ComponentSessionPanelEntry'
import { RecordExamplesRecordExamples as RecordExamples } from '@afakt/fixtures'

export default {
  title: 'Platforms/Web/Views/Component/Session panel entry',
  component: ComponentSessionPanelEntry,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <RecordExamples object="component" layout="session-panel-entry" View={ComponentSessionPanelEntry} />
)
