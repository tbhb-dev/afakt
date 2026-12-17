import React from 'react'
import { ListRow, type RecordData } from '../record-surfaces'
import './list-row.css'

export function IssueListRow({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <ListRow record={record} type="Issue" className="issue-list-row"
    labels={['Title', 'Status', 'Assignee', 'Readiness', 'Node ID']} />
}
