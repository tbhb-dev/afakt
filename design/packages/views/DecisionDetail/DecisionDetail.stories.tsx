import React from 'react'
import { DecisionDetail } from './DecisionDetail'
import { RecordExamplesRecordExamples as RecordExamples } from '@afakt/fixtures'

export default {
  title: 'Platforms/Web/Views/Decision/Detail',
  component: DecisionDetail,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <RecordExamples object="decision" layout="detail" View={DecisionDetail} />
)
