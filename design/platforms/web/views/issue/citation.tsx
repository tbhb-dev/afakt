import React from 'react'
import { Citation, type RecordData } from '../record-surfaces'
import './citation.css'

export function IssueCitation({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <Citation record={record} type="Issue" className="issue-citation"
    labels={['Title', 'Status', 'Assignee', 'Readiness', 'Node ID']} />
}
