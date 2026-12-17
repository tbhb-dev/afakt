import React from 'react'
import { CycleCitation } from './CycleCitation'
import { RecordExamplesRecordExamples as RecordExamples } from '@afakt/fixtures'

export default {
  title: 'Platforms/Web/Views/Cycle/Citation',
  component: CycleCitation,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <RecordExamples object="cycle" layout="citation" View={CycleCitation} />
)
