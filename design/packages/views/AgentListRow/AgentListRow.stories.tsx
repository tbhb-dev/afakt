import React from 'react'
import { AgentListRow } from './AgentListRow'
import { ObjectExamplesExamples as Examples } from '@afakt/fixtures'

export default {
  title: 'Platforms/Web/Views/Agent/List row',
  component: AgentListRow,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="agent" layout="list-row" View={AgentListRow} />
)
