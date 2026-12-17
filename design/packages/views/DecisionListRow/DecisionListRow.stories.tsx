import React from 'react'
import { DecisionListRow } from './DecisionListRow'
import { RecordExamplesRecordExamples as RecordExamples } from '@afakt/fixtures'

export default {
  title: 'Platforms/Web/Views/Decision/List row',
  component: DecisionListRow,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <RecordExamples object="decision" layout="list-row" View={DecisionListRow} />
)
