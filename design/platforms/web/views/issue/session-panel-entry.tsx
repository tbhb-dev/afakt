import React from 'react'
import { SessionPanelEntry, type RecordData } from '../record-surfaces'
import './session-panel-entry.css'

export function IssueSessionPanelEntry({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <SessionPanelEntry record={record} type="Issue" className="issue-session-panel-entry"
    labels={['Title', 'Status', 'Assignee', 'Readiness', 'Node ID']} />
}
