import React from 'react'
import { EnvironmentCitation } from './citation'
import { RecordExamples } from '../record-examples'

export default {
  title: 'Platforms/Web/Views/Environment/Citation',
  component: EnvironmentCitation,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <RecordExamples object="environment" layout="citation" View={EnvironmentCitation} />
)
