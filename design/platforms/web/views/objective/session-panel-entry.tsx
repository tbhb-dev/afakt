import React from 'react'
import { SessionPanelEntry, type RecordData } from '../record-surfaces'
import './session-panel-entry.css'

export function ObjectiveSessionPanelEntry({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <SessionPanelEntry record={record} type="Objective" className="objective-session-panel-entry"
    labels={['Outcome', 'Target', 'Owner', 'Period', 'Baseline date']} />
}
