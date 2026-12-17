import React from 'react'
import { SessionPanelEntry, type RecordData } from '@afakt/ui'
import './ReviewSessionPanelEntry.css'

export function ReviewSessionPanelEntry({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <SessionPanelEntry record={record} type="Review" className="review-session-panel-entry"
    labels={['Summary', 'Verdict', 'Reviewer', 'Head revision', 'Submission time']} />
}
