import React from 'react'
import { CredentialListRow } from './CredentialListRow'
import { RecordExamplesRecordExamples as RecordExamples } from '@afakt/fixtures'

export default {
  title: 'Platforms/Web/Views/Credential/List row',
  component: CredentialListRow,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <RecordExamples object="credential" layout="list-row" View={CredentialListRow} />
)
