import React from 'react'
import { SessionPanelEntry, type RecordData } from '@afakt/ui'
import './KeyResultSessionPanelEntry.css'

export function KeyResultSessionPanelEntry({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <SessionPanelEntry record={record} type="Key result" className="key-result-session-panel-entry"
    labels={['Measure', 'Progress', 'Owner', 'Target', 'Score time']} />
}
