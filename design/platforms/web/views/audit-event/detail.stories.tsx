import React from 'react'
import { AuditEventDetail } from './detail'
import { Examples } from '../object-examples'

export default {
  title: 'Platforms/Web/Views/Audit event/Detail',
  component: AuditEventDetail,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="audit-event" layout="detail" View={AuditEventDetail} />
)
