import React from 'react'
import { AuditEventCard } from './AuditEventCard'
import { ObjectExamplesExamples as Examples } from '@afakt/fixtures'

export default {
  title: 'Platforms/Web/Views/Audit event/Card',
  component: AuditEventCard,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="audit-event" layout="card" View={AuditEventCard} />
)
