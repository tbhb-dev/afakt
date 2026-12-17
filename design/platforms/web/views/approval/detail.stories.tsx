import React from 'react'
import { ApprovalDetail } from './detail'
import { Examples } from '../object-examples'

export default {
  title: 'Platforms/Web/Views/Approval/Detail',
  component: ApprovalDetail,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="approval" layout="detail" View={ApprovalDetail} />
)
