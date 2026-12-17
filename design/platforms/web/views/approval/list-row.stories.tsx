import React from 'react'
import { ApprovalListRow } from './list-row'
import { Examples } from '../object-examples'

export default {
  title: 'Platforms/Web/Views/Approval/List row',
  component: ApprovalListRow,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="approval" layout="list-row" View={ApprovalListRow} />
)
