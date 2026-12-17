import React from 'react'
import { AgentCard } from './AgentCard'
import { ObjectExamplesExamples as Examples } from '@afakt/fixtures'

export default {
  title: 'Platforms/Web/Views/Agent/Card',
  component: AgentCard,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="agent" layout="card" View={AgentCard} />
)
