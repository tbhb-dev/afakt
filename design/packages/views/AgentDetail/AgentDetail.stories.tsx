import React from 'react'
import { AgentDetail } from './AgentDetail'
import { ObjectExamplesExamples as Examples } from '@afakt/fixtures'

export default {
  title: 'Platforms/Web/Views/Agent/Detail',
  component: AgentDetail,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="agent" layout="detail" View={AgentDetail} />
)
