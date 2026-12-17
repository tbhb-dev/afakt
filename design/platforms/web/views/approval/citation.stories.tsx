import React from 'react'
import { ApprovalCitation } from './citation'
import { Examples } from '../object-examples'

export default {
  title: 'Platforms/Web/Views/Approval/Citation',
  component: ApprovalCitation,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="approval" layout="citation" View={ApprovalCitation} />
)
