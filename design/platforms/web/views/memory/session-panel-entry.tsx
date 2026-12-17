import React from 'react'
import { SessionPanelEntry, type RecordData } from '../record-surfaces'
import './session-panel-entry.css'

export function MemorySessionPanelEntry({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <SessionPanelEntry record={record} type="Memory" className="memory-session-panel-entry"
    labels={['Summary', 'Source', 'Sponsor', 'Retention limit', 'Capture time']} />
}
