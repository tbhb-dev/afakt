import React from 'react'
import { AgentCitation } from './AgentCitation'
import { ObjectExamplesExamples as Examples } from '@afakt/fixtures'

export default {
  title: 'Platforms/Web/Views/Agent/Citation',
  component: AgentCitation,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="agent" layout="citation" View={AgentCitation} />
)
