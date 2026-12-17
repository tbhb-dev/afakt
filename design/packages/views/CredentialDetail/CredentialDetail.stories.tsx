import React from 'react'
import { CredentialDetail } from './CredentialDetail'
import { RecordExamplesRecordExamples as RecordExamples } from '@afakt/fixtures'

export default {
  title: 'Platforms/Web/Views/Credential/Detail',
  component: CredentialDetail,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <RecordExamples object="credential" layout="detail" View={CredentialDetail} />
)
