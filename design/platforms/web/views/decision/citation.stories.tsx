import React from 'react'
import { DecisionCitation } from './citation'
import { RecordExamples } from '../record-examples'

export default {
  title: 'Platforms/Web/Views/Decision/Citation',
  component: DecisionCitation,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <RecordExamples object="decision" layout="citation" View={DecisionCitation} />
)
