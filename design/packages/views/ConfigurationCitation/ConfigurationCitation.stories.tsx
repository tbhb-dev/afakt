import React from 'react'
import { ConfigurationCitation } from './ConfigurationCitation'
import { RecordExamplesRecordExamples as RecordExamples } from '@afakt/fixtures'

export default {
  title: 'Platforms/Web/Views/Configuration/Citation',
  component: ConfigurationCitation,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <RecordExamples object="configuration" layout="citation" View={ConfigurationCitation} />
)
