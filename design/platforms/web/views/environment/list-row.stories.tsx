import React from 'react'
import { EnvironmentListRow } from './list-row'
import { RecordExamples } from '../record-examples'

export default {
  title: 'Platforms/Web/Views/Environment/List row',
  component: EnvironmentListRow,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <RecordExamples object="environment" layout="list-row" View={EnvironmentListRow} />
)
