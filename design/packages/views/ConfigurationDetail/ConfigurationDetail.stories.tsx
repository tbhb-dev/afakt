import React from 'react'
import { ConfigurationDetail } from './ConfigurationDetail'
import { RecordExamplesRecordExamples as RecordExamples } from '@afakt/fixtures'

export default {
  title: 'Platforms/Web/Views/Configuration/Detail',
  component: ConfigurationDetail,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <RecordExamples object="configuration" layout="detail" View={ConfigurationDetail} />
)
