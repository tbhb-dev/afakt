import React from 'react'
import { Detail, type RecordData } from '../record-surfaces'
import './detail.css'

export function PersonDetail({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <Detail record={record} type="Person" className="person-detail"
    labels={['Display name', 'Role', 'Team', 'Scope', 'Identity key']}
    action="Edit profile" role="profile owner" />
}
