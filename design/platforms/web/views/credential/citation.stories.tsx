import React from 'react'
import { CredentialCitation } from './citation'
import { RecordExamples } from '../record-examples'

export default {
  title: 'Platforms/Web/Views/Credential/Citation',
  component: CredentialCitation,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <RecordExamples object="credential" layout="citation" View={CredentialCitation} />
)
