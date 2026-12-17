import React from 'react'
import { SessionPanelEntry, type RecordData } from '../record-surfaces'
import './session-panel-entry.css'

export function ReviewSessionPanelEntry({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <SessionPanelEntry record={record} type="Review" className="review-session-panel-entry"
    labels={['Summary', 'Verdict', 'Reviewer', 'Head revision', 'Submission time']} />
}
