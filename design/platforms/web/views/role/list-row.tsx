import React from 'react'
import { ListRow, type RecordData } from '../record-surfaces'
import './list-row.css'

export function RoleListRow({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <ListRow record={record} type="Role" className="role-list-row"
    labels={['Name', 'Permitted acts', 'Administrator', 'Scope', 'Revision']} />
}
