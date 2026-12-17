import React from 'react'
import { DefectDetail } from './detail'
import { RecordExamples } from '../record-examples'

export default {
  title: 'Platforms/Web/Views/Defect/Detail',
  component: DefectDetail,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <RecordExamples object="defect" layout="detail" View={DefectDetail} />
)
