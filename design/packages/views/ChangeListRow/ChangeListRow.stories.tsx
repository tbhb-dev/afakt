import React from 'react'
import { ChangeListRow } from './ChangeListRow'
import { ObjectExamplesExamples as Examples } from '@afakt/fixtures'

export default {
  title: 'Platforms/Web/Views/Change/List row',
  component: ChangeListRow,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="change" layout="list-row" View={ChangeListRow} />
)
