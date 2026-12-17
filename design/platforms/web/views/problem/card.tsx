import React from 'react'
import { Card, type RecordData } from '../record-surfaces'

export function ProblemCard({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <Card record={record} type="Problem" className="problem-card"
    labels={['Summary', 'Cause', 'Investigator', 'Workaround', 'Last recurrence']} />
}
