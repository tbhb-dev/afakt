import React from 'react'
import { Citation, type RecordData } from '../record-surfaces'
import './citation.css'

export function ProblemCitation({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <Citation record={record} type="Problem" className="problem-citation"
    labels={['Summary', 'Cause', 'Investigator', 'Workaround', 'Last recurrence']} />
}
