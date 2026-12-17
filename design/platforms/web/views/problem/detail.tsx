import React from 'react'
import { Detail, type RecordData } from '../record-surfaces'
import './detail.css'

export function ProblemDetail({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <Detail record={record} type="Problem" className="problem-detail"
    labels={['Summary', 'Cause', 'Investigator', 'Workaround', 'Last recurrence']}
    action="Verify resolution" role="investigator" />
}
