import React from 'react'
import { ChangeListRow } from './list-row'
import { Examples } from '../object-examples'

export default {
  title: 'Platforms/Web/Views/Change/List row',
  component: ChangeListRow,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="change" layout="list-row" View={ChangeListRow} />
)
