import React from 'react'
import { AuditEventCitation } from './citation'
import { Examples } from '../object-examples'

export default {
  title: 'Platforms/Web/Views/Audit event/Citation',
  component: AuditEventCitation,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="audit-event" layout="citation" View={AuditEventCitation} />
)
