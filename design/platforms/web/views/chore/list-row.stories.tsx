import React from 'react'
import { ChoreListRow } from './list-row'
import { Examples } from '../object-examples'

export default {
  title: 'Platforms/Web/Views/Chore/List row',
  component: ChoreListRow,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="chore" layout="list-row" View={ChoreListRow} />
)
