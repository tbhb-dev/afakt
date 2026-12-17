import React from 'react'
import { CredentialCitation } from './CredentialCitation'
import { RecordExamplesRecordExamples as RecordExamples } from '@afakt/fixtures'

export default {
  title: 'Platforms/Web/Views/Credential/Citation',
  component: CredentialCitation,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <RecordExamples object="credential" layout="citation" View={CredentialCitation} />
)
