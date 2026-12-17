import React from 'react'
import { AgentCitation } from './citation'
import { Examples } from '../object-examples'

export default {
  title: 'Platforms/Web/Views/Agent/Citation',
  component: AgentCitation,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="agent" layout="citation" View={AgentCitation} />
)
