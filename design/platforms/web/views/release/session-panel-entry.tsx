import React from 'react'
import { SessionPanelEntry, type RecordData } from '../record-surfaces'
import './session-panel-entry.css'

export function ReleaseSessionPanelEntry({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <SessionPanelEntry record={record} type="Release" className="release-session-panel-entry"
    labels={['Version', 'Destination results', 'Publisher', 'Artifact digest', 'Tag time']} />
}
