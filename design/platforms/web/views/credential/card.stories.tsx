import React from 'react'
import { CredentialCard } from './card'
import { RecordExamples } from '../record-examples'

export default {
  title: 'Platforms/Web/Views/Credential/Card',
  component: CredentialCard,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <RecordExamples object="credential" layout="card" View={CredentialCard} />
)
