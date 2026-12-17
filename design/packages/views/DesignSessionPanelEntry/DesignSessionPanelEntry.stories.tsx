import React from 'react'
import { DesignSessionPanelEntry } from './DesignSessionPanelEntry'
import { RecordExamplesRecordExamples as RecordExamples } from '@afakt/fixtures'

export default {
  title: 'Platforms/Web/Views/Design/Session panel entry',
  component: DesignSessionPanelEntry,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <RecordExamples object="design" layout="session-panel-entry" View={DesignSessionPanelEntry} />
)
