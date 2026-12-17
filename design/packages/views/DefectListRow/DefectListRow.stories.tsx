import React from 'react'
import { DefectListRow } from './DefectListRow'
import { RecordExamplesRecordExamples as RecordExamples } from '@afakt/fixtures'

export default {
  title: 'Platforms/Web/Views/Defect/List row',
  component: DefectListRow,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <RecordExamples object="defect" layout="list-row" View={DefectListRow} />
)
