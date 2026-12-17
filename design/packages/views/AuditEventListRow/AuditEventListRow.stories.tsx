import React from 'react'
import { AuditEventListRow } from './AuditEventListRow'
import { ObjectExamplesExamples as Examples } from '@afakt/fixtures'

export default {
  title: 'Platforms/Web/Views/Audit event/List row',
  component: AuditEventListRow,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="audit-event" layout="list-row" View={AuditEventListRow} />
)
