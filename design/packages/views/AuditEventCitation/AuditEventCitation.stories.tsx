import React from 'react'
import { AuditEventCitation } from './AuditEventCitation'
import { ObjectExamplesExamples as Examples } from '@afakt/fixtures'

export default {
  title: 'Platforms/Web/Views/Audit event/Citation',
  component: AuditEventCitation,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="audit-event" layout="citation" View={AuditEventCitation} />
)
