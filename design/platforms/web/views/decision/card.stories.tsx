import React from 'react'
import { DecisionCard } from './card'
import { RecordExamples } from '../record-examples'

export default {
  title: 'Platforms/Web/Views/Decision/Card',
  component: DecisionCard,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <RecordExamples object="decision" layout="card" View={DecisionCard} />
)
