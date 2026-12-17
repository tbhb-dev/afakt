import React from 'react'
import { AuditEventListRow } from './list-row'
import { Examples } from '../object-examples'

export default {
  title: 'Platforms/Web/Views/Audit event/List row',
  component: AuditEventListRow,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="audit-event" layout="list-row" View={AuditEventListRow} />
)
