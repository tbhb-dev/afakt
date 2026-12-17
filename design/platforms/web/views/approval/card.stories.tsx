import React from 'react'
import { ApprovalCard } from './card'
import { Examples } from '../object-examples'

export default {
  title: 'Platforms/Web/Views/Approval/Card',
  component: ApprovalCard,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="approval" layout="card" View={ApprovalCard} />
)
