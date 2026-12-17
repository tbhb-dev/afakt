import React from 'react'
import { DecisionCard } from './DecisionCard'
import { RecordExamplesRecordExamples as RecordExamples } from '@afakt/fixtures'

export default {
  title: 'Platforms/Web/Views/Decision/Card',
  component: DecisionCard,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <RecordExamples object="decision" layout="card" View={DecisionCard} />
)
