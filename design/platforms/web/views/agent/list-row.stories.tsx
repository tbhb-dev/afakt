import React from 'react'
import { AgentListRow } from './list-row'
import { Examples } from '../object-examples'

export default {
  title: 'Platforms/Web/Views/Agent/List row',
  component: AgentListRow,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="agent" layout="list-row" View={AgentListRow} />
)
