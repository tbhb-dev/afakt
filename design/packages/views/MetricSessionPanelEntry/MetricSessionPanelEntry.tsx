import React from 'react'
import { SessionPanelEntry, type RecordData } from '@afakt/ui'
import './MetricSessionPanelEntry.css'

export function MetricSessionPanelEntry({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <SessionPanelEntry record={record} type="Metric" className="metric-session-panel-entry"
    labels={['Measure', 'Value', 'Analyst', 'Unit', 'Sample time']} />
}
