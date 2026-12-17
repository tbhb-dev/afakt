import React from 'react'
import { AlarmSessionPanelEntry } from './AlarmSessionPanelEntry'
import { ObjectExamplesExamples as Examples } from '@afakt/fixtures'

export default {
  title: 'Platforms/Web/Views/Alarm/Session panel entry',
  component: AlarmSessionPanelEntry,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="alarm" layout="session-panel-entry" View={AlarmSessionPanelEntry} />
)
