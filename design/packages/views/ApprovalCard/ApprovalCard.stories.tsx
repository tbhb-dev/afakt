import React from 'react'
import { ApprovalCard } from './ApprovalCard'
import { ObjectExamplesExamples as Examples } from '@afakt/fixtures'

export default {
  title: 'Platforms/Web/Views/Approval/Card',
  component: ApprovalCard,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="approval" layout="card" View={ApprovalCard} />
)
