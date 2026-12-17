import React from 'react'
import { Detail, type RecordData } from '../record-surfaces'
import './detail.css'

export function IssueDetail({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <Detail record={record} type="Issue" className="issue-detail"
    labels={['Title', 'Status', 'Assignee', 'Readiness', 'Node ID']}
    action="Submit for refinement" role="triage owner or delegated agent" />
}
