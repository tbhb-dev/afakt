import React from 'react'
import { BuildListRow } from './BuildListRow'
import { ObjectExamplesExamples as Examples } from '@afakt/fixtures'

export default {
  title: 'Platforms/Web/Views/Build/List row',
  component: BuildListRow,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="build" layout="list-row" View={BuildListRow} />
)
