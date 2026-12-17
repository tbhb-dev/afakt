import React from 'react'
import { EnvironmentDetail } from './EnvironmentDetail'
import { RecordExamplesRecordExamples as RecordExamples } from '@afakt/fixtures'

export default {
  title: 'Platforms/Web/Views/Environment/Detail',
  component: EnvironmentDetail,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <RecordExamples object="environment" layout="detail" View={EnvironmentDetail} />
)
