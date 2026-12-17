import React from 'react'
import { CredentialListRow } from './list-row'
import { RecordExamples } from '../record-examples'

export default {
  title: 'Platforms/Web/Views/Credential/List row',
  component: CredentialListRow,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <RecordExamples object="credential" layout="list-row" View={CredentialListRow} />
)
