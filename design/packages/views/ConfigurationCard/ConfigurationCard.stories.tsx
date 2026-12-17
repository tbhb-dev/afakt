import React from 'react'
import { ConfigurationCard } from './ConfigurationCard'
import { RecordExamplesRecordExamples as RecordExamples } from '@afakt/fixtures'

export default {
  title: 'Platforms/Web/Views/Configuration/Card',
  component: ConfigurationCard,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <RecordExamples object="configuration" layout="card" View={ConfigurationCard} />
)
