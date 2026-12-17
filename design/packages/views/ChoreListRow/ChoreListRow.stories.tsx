import React from 'react'
import { ChoreListRow } from './ChoreListRow'
import { ObjectExamplesExamples as Examples } from '@afakt/fixtures'

export default {
  title: 'Platforms/Web/Views/Chore/List row',
  component: ChoreListRow,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="chore" layout="list-row" View={ChoreListRow} />
)
