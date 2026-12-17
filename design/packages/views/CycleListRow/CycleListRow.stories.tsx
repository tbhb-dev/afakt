import React from 'react'
import { CycleListRow } from './CycleListRow'
import { RecordExamplesRecordExamples as RecordExamples } from '@afakt/fixtures'

export default {
  title: 'Platforms/Web/Views/Cycle/List row',
  component: CycleListRow,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <RecordExamples object="cycle" layout="list-row" View={CycleListRow} />
)
