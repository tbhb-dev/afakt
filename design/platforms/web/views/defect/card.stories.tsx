import React from 'react'
import { DefectCard } from './card'
import { RecordExamples } from '../record-examples'

export default {
  title: 'Platforms/Web/Views/Defect/Card',
  component: DefectCard,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <RecordExamples object="defect" layout="card" View={DefectCard} />
)
