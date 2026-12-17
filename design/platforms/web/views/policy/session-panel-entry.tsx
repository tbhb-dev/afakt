import React from 'react'
import { SessionPanelEntry, type RecordData } from '../record-surfaces'
import './session-panel-entry.css'

export function PolicySessionPanelEntry({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <SessionPanelEntry record={record} type="Policy" className="policy-session-panel-entry"
    labels={['Name', 'Effect', 'Policy owner', 'Conditions', 'Revision']} />
}
