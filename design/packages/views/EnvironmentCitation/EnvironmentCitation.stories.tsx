import React from 'react'
import { EnvironmentCitation } from './EnvironmentCitation'
import { RecordExamplesRecordExamples as RecordExamples } from '@afakt/fixtures'

export default {
  title: 'Platforms/Web/Views/Environment/Citation',
  component: EnvironmentCitation,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <RecordExamples object="environment" layout="citation" View={EnvironmentCitation} />
)
