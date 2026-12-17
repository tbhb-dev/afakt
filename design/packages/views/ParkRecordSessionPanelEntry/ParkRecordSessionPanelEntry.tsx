import React from 'react'
import { SessionPanelEntry, type RecordData } from '@afakt/ui'
import './ParkRecordSessionPanelEntry.css'

export function ParkRecordSessionPanelEntry({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <SessionPanelEntry record={record} type="Park record" className="park-record-session-panel-entry"
    labels={['Rule', 'Event key', 'Operator', 'Failure', 'Park time']} />
}
