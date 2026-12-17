import React from 'react'
import { AgentCard } from './card'
import { Examples } from '../object-examples'

export default {
  title: 'Platforms/Web/Views/Agent/Card',
  component: AgentCard,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="agent" layout="card" View={AgentCard} />
)
