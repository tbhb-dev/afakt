import React from 'react'
import { CheckRunListRow } from './list-row'
import { Examples } from '../object-examples'

export default {
  title: 'Platforms/Web/Views/Check run/List row',
  component: CheckRunListRow,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="check-run" layout="list-row" View={CheckRunListRow} />
)
