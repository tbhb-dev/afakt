import React from 'react'
import { ConfigurationDetail } from './detail'
import { RecordExamples } from '../record-examples'

export default {
  title: 'Platforms/Web/Views/Configuration/Detail',
  component: ConfigurationDetail,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <RecordExamples object="configuration" layout="detail" View={ConfigurationDetail} />
)
