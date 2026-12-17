import React from 'react'
import { AuditEventSessionPanelEntry } from './AuditEventSessionPanelEntry'
import { ObjectExamplesExamples as Examples } from '@afakt/fixtures'

export default {
  title: 'Platforms/Web/Views/Audit event/Session panel entry',
  component: AuditEventSessionPanelEntry,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="audit-event" layout="session-panel-entry" View={AuditEventSessionPanelEntry} />
)
