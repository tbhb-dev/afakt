import React from 'react'
import { CycleCard } from './card'
import { RecordExamples } from '../record-examples'

export default {
  title: 'Platforms/Web/Views/Cycle/Card',
  component: CycleCard,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <RecordExamples object="cycle" layout="card" View={CycleCard} />
)
