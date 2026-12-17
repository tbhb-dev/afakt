import React from 'react'
import { ComponentListRow } from './list-row'
import { RecordExamples } from '../record-examples'

export default {
  title: 'Platforms/Web/Views/Component/List row',
  component: ComponentListRow,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <RecordExamples object="component" layout="list-row" View={ComponentListRow} />
)
