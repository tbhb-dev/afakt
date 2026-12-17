import React from 'react'
import { Citation, type RecordData } from '../record-surfaces'
import './citation.css'

export function RoleCitation({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <Citation record={record} type="Role" className="role-citation"
    labels={['Name', 'Permitted acts', 'Administrator', 'Scope', 'Revision']} />
}
