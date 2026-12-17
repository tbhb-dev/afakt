import React from 'react'
import { ApprovalCitation } from './ApprovalCitation'
import { ObjectExamplesExamples as Examples } from '@afakt/fixtures'

export default {
  title: 'Platforms/Web/Views/Approval/Citation',
  component: ApprovalCitation,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="approval" layout="citation" View={ApprovalCitation} />
)
