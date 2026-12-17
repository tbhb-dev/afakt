import React from 'react'
import { AgentDetail } from './detail'
import { Examples } from '../object-examples'

export default {
  title: 'Platforms/Web/Views/Agent/Detail',
  component: AgentDetail,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="agent" layout="detail" View={AgentDetail} />
)
