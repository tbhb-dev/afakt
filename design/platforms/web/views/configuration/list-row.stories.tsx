import React from 'react'
import { ConfigurationListRow } from './list-row'
import { RecordExamples } from '../record-examples'

export default {
  title: 'Platforms/Web/Views/Configuration/List row',
  component: ConfigurationListRow,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <RecordExamples object="configuration" layout="list-row" View={ConfigurationListRow} />
)
