import React from 'react'
import { DefectCard } from './DefectCard'
import { RecordExamplesRecordExamples as RecordExamples } from '@afakt/fixtures'

export default {
  title: 'Platforms/Web/Views/Defect/Card',
  component: DefectCard,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <RecordExamples object="defect" layout="card" View={DefectCard} />
)
