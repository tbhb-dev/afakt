import React from 'react'
import { SessionPanelEntry, type RecordData } from '@afakt/ui'
import './FlagSessionPanelEntry.css'

export function FlagSessionPanelEntry({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <SessionPanelEntry record={record} type="Flag" className="flag-session-panel-entry"
    labels={['Key', 'Allocation', 'Maintainer', 'Fallback', 'Rule revision']} />
}
