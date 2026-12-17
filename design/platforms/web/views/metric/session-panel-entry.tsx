import React from 'react'
import { SessionPanelEntry, type RecordData } from '../record-surfaces'
import './session-panel-entry.css'

export function MetricSessionPanelEntry({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <SessionPanelEntry record={record} type="Metric" className="metric-session-panel-entry"
    labels={['Measure', 'Value', 'Analyst', 'Unit', 'Sample time']} />
}
