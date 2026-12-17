import React from 'react'
import { SessionPanelEntry, type RecordData } from '@afakt/ui'
import './InitiativeSessionPanelEntry.css'

export function InitiativeSessionPanelEntry({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <SessionPanelEntry record={record} type="Initiative" className="initiative-session-panel-entry"
    labels={['Outcome', 'Target', 'Owner', 'Baseline', 'Target date']} />
}
