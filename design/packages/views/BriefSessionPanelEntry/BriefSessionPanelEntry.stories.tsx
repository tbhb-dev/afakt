import React from 'react'
import { BriefSessionPanelEntry } from './BriefSessionPanelEntry'
import { ObjectExamplesExamples as Examples } from '@afakt/fixtures'

export default {
  title: 'Platforms/Web/Views/Brief/Session panel entry',
  component: BriefSessionPanelEntry,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="brief" layout="session-panel-entry" View={BriefSessionPanelEntry} />
)
