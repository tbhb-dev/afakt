import React from 'react'
import { AuditEventDetail } from './AuditEventDetail'
import { ObjectExamplesExamples as Examples } from '@afakt/fixtures'

export default {
  title: 'Platforms/Web/Views/Audit event/Detail',
  component: AuditEventDetail,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="audit-event" layout="detail" View={AuditEventDetail} />
)
