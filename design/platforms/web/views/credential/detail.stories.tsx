import React from 'react'
import { CredentialDetail } from './detail'
import { RecordExamples } from '../record-examples'

export default {
  title: 'Platforms/Web/Views/Credential/Detail',
  component: CredentialDetail,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <RecordExamples object="credential" layout="detail" View={CredentialDetail} />
)
