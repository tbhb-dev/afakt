import React from 'react'
import { EnvironmentDetail } from './detail'
import { RecordExamples } from '../record-examples'

export default {
  title: 'Platforms/Web/Views/Environment/Detail',
  component: EnvironmentDetail,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <RecordExamples object="environment" layout="detail" View={EnvironmentDetail} />
)
