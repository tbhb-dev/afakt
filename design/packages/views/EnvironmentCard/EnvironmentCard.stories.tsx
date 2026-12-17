import React from 'react'
import { EnvironmentCard } from './EnvironmentCard'
import { RecordExamplesRecordExamples as RecordExamples } from '@afakt/fixtures'

export default {
  title: 'Platforms/Web/Views/Environment/Card',
  component: EnvironmentCard,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <RecordExamples object="environment" layout="card" View={EnvironmentCard} />
)
