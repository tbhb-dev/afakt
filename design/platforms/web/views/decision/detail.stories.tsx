import React from 'react'
import { DecisionDetail } from './detail'
import { RecordExamples } from '../record-examples'

export default {
  title: 'Platforms/Web/Views/Decision/Detail',
  component: DecisionDetail,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <RecordExamples object="decision" layout="detail" View={DecisionDetail} />
)
