import React from 'react'
import { SessionPanelEntry, type RecordData } from '../record-surfaces'
import './session-panel-entry.css'

export function PersonSessionPanelEntry({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <SessionPanelEntry record={record} type="Person" className="person-session-panel-entry"
    labels={['Display name', 'Role', 'Team', 'Scope', 'Identity key']} />
}
