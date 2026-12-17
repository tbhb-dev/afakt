import React from 'react'
import { CycleCitation } from './citation'
import { RecordExamples } from '../record-examples'

export default {
  title: 'Platforms/Web/Views/Cycle/Citation',
  component: CycleCitation,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <RecordExamples object="cycle" layout="citation" View={CycleCitation} />
)
