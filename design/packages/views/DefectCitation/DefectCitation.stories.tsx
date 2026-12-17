import React from 'react'
import { DefectCitation } from './DefectCitation'
import { RecordExamplesRecordExamples as RecordExamples } from '@afakt/fixtures'

export default {
  title: 'Platforms/Web/Views/Defect/Citation',
  component: DefectCitation,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <RecordExamples object="defect" layout="citation" View={DefectCitation} />
)
