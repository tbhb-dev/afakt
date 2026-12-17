import React from 'react'
import { CheckRunListRow } from './CheckRunListRow'
import { ObjectExamplesExamples as Examples } from '@afakt/fixtures'

export default {
  title: 'Platforms/Web/Views/Check run/List row',
  component: CheckRunListRow,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="check-run" layout="list-row" View={CheckRunListRow} />
)
