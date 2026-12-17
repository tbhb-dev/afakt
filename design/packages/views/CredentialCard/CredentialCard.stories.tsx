import React from 'react'
import { CredentialCard } from './CredentialCard'
import { RecordExamplesRecordExamples as RecordExamples } from '@afakt/fixtures'

export default {
  title: 'Platforms/Web/Views/Credential/Card',
  component: CredentialCard,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <RecordExamples object="credential" layout="card" View={CredentialCard} />
)
