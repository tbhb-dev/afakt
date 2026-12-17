import React from 'react'
import { SessionPanelEntry, type RecordData } from '../record-surfaces'
import './session-panel-entry.css'

export function RepositorySessionPanelEntry({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <SessionPanelEntry record={record} type="Repository" className="repository-session-panel-entry"
    labels={['Name', 'Default branch', 'Owner', 'Visibility', 'Provider node']} />
}
