import React from 'react'
import { ApprovalDetail } from './ApprovalDetail'
import { ObjectExamplesExamples as Examples } from '@afakt/fixtures'

export default {
  title: 'Platforms/Web/Views/Approval/Detail',
  component: ApprovalDetail,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="approval" layout="detail" View={ApprovalDetail} />
)
