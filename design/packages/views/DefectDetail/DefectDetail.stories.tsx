import React from 'react'
import { DefectDetail } from './DefectDetail'
import { RecordExamplesRecordExamples as RecordExamples } from '@afakt/fixtures'

export default {
  title: 'Platforms/Web/Views/Defect/Detail',
  component: DefectDetail,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <RecordExamples object="defect" layout="detail" View={DefectDetail} />
)
