import React from 'react'
import { BuildListRow } from './list-row'
import { Examples } from '../object-examples'

export default {
  title: 'Platforms/Web/Views/Build/List row',
  component: BuildListRow,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="build" layout="list-row" View={BuildListRow} />
)
