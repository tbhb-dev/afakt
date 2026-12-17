import React from 'react'
import { ComponentCard } from './ComponentCard'
import { RecordExamplesRecordExamples as RecordExamples } from '@afakt/fixtures'

export default {
  title: 'Platforms/Web/Views/Component/Card',
  component: ComponentCard,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <RecordExamples object="component" layout="card" View={ComponentCard} />
)
