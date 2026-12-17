import React from 'react'
import { Card, type RecordData } from '../record-surfaces'

export function RoleCard({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <Card record={record} type="Role" className="role-card"
    labels={['Name', 'Permitted acts', 'Administrator', 'Scope', 'Revision']} />
}
