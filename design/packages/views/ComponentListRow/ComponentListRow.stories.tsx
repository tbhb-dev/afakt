import React from 'react'
import { ComponentListRow } from './ComponentListRow'
import { RecordExamplesRecordExamples as RecordExamples } from '@afakt/fixtures'

export default {
  title: 'Platforms/Web/Views/Component/List row',
  component: ComponentListRow,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <RecordExamples object="component" layout="list-row" View={ComponentListRow} />
)
