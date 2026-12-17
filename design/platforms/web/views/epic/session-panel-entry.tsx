import React from 'react'
import { SessionPanelEntry, type RecordData } from '../record-surfaces'
import './session-panel-entry.css'

export function EpicSessionPanelEntry({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <SessionPanelEntry record={record} type="Epic" className="epic-session-panel-entry"
    labels={['Capability', 'Acceptance criteria', 'Owner', 'Child progress', 'Target date']} />
}
