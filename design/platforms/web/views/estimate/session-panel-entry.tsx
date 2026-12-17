import React from 'react'
import { SessionPanelEntry, type RecordData } from '../record-surfaces'
import './session-panel-entry.css'

export function EstimateSessionPanelEntry({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <SessionPanelEntry record={record} type="Estimate" className="estimate-session-panel-entry"
    labels={['Scope label', 'Value', 'Estimator', 'Unit', 'Scope revision']} />
}
