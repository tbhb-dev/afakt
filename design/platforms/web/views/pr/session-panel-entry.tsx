import React from 'react'
import { SessionPanelEntry, type RecordData } from '../record-surfaces'
import './session-panel-entry.css'

export function PRSessionPanelEntry({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <SessionPanelEntry record={record} type="PR" className="pr-session-panel-entry"
    labels={['Title', 'Head revision', 'Author', 'Base branch', 'Provider number']} />
}
