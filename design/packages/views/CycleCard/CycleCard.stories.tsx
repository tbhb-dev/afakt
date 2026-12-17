import React from 'react'
import { CycleCard } from './CycleCard'
import { RecordExamplesRecordExamples as RecordExamples } from '@afakt/fixtures'

export default {
  title: 'Platforms/Web/Views/Cycle/Card',
  component: CycleCard,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <RecordExamples object="cycle" layout="card" View={CycleCard} />
)
