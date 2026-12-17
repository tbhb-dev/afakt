import React from 'react'
import { CycleDetail } from './CycleDetail'
import { RecordExamplesRecordExamples as RecordExamples } from '@afakt/fixtures'

export default {
  title: 'Platforms/Web/Views/Cycle/Detail',
  component: CycleDetail,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <RecordExamples object="cycle" layout="detail" View={CycleDetail} />
)
