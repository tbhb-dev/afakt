import React from 'react'
import { Detail, type RecordData } from '../record-surfaces'
import './detail.css'

export function RoleDetail({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <Detail record={record} type="Role" className="role-detail"
    labels={['Name', 'Permitted acts', 'Administrator', 'Scope', 'Revision']}
    action="Propose assignment" role="identity administrator" />
}
