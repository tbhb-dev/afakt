import React from 'react'
import { SessionPanelEntry, type RecordData } from '../record-surfaces'
import './session-panel-entry.css'

export function RequestSessionPanelEntry({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <SessionPanelEntry record={record} type="Request" className="request-session-panel-entry"
    labels={['Subject', 'Requested action', 'Recipient', 'Variant', 'Request time']} />
}
