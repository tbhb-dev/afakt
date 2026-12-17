import React from 'react'
import { DefectCitation } from './citation'
import { RecordExamples } from '../record-examples'

export default {
  title: 'Platforms/Web/Views/Defect/Citation',
  component: DefectCitation,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <RecordExamples object="defect" layout="citation" View={DefectCitation} />
)
