import React from 'react'
import { SessionPanelEntry, type RecordData } from '../record-surfaces'
import './session-panel-entry.css'

export function FeedbackSessionPanelEntry({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <SessionPanelEntry record={record} type="Feedback" className="feedback-session-panel-entry"
    labels={['Summary', 'Reported effect', 'Triage owner', 'Channel', 'Received time']} />
}
