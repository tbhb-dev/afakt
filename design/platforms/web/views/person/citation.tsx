import React from 'react'
import { Citation, type RecordData } from '../record-surfaces'
import './citation.css'

export function PersonCitation({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <Citation record={record} type="Person" className="person-citation"
    labels={['Display name', 'Role', 'Team', 'Scope', 'Identity key']} />
}
