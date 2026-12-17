import React from 'react'
import { ConfigurationCitation } from './citation'
import { RecordExamples } from '../record-examples'

export default {
  title: 'Platforms/Web/Views/Configuration/Citation',
  component: ConfigurationCitation,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <RecordExamples object="configuration" layout="citation" View={ConfigurationCitation} />
)
