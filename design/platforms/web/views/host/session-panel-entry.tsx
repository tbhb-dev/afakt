import React from 'react'
import { SessionPanelEntry, type RecordData } from '../record-surfaces'
import './session-panel-entry.css'

export function HostSessionPanelEntry({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <SessionPanelEntry record={record} type="Host" className="host-session-panel-entry"
    labels={['Name', 'Capacity', 'Operator', 'Last sample', 'Machine class']} />
}
