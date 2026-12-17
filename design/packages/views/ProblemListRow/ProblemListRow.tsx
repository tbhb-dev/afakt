import React from 'react'
import { ListRow, type RecordData } from '@afakt/ui'
import './ProblemListRow.css'

export function ProblemListRow({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <ListRow record={record} type="Problem" className="problem-list-row"
    labels={['Summary', 'Cause', 'Investigator', 'Workaround', 'Last recurrence']} />
}
