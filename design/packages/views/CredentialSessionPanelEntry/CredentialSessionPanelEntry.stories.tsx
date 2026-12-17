import React from 'react'
import { CredentialSessionPanelEntry } from './CredentialSessionPanelEntry'
import { RecordExamplesRecordExamples as RecordExamples } from '@afakt/fixtures'

export default {
  title: 'Platforms/Web/Views/Credential/Session panel entry',
  component: CredentialSessionPanelEntry,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <RecordExamples object="credential" layout="session-panel-entry" View={CredentialSessionPanelEntry} />
)
