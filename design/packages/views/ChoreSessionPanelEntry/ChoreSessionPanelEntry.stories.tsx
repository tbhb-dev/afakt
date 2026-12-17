import React from 'react'
import { ChoreSessionPanelEntry } from './ChoreSessionPanelEntry'
import { ObjectExamplesExamples as Examples } from '@afakt/fixtures'

export default {
  title: 'Platforms/Web/Views/Chore/Session panel entry',
  component: ChoreSessionPanelEntry,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="chore" layout="session-panel-entry" View={ChoreSessionPanelEntry} />
)
