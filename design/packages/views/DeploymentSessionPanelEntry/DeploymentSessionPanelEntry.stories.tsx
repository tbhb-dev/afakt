import React from 'react'
import { DeploymentSessionPanelEntry } from './DeploymentSessionPanelEntry'
import { RecordExamplesRecordExamples as RecordExamples } from '@afakt/fixtures'

export default {
  title: 'Platforms/Web/Views/Deployment/Session panel entry',
  component: DeploymentSessionPanelEntry,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <RecordExamples object="deployment" layout="session-panel-entry" View={DeploymentSessionPanelEntry} />
)
