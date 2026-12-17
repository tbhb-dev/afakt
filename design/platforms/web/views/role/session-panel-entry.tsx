import React from 'react'
import { SessionPanelEntry, type RecordData } from '../record-surfaces'
import './session-panel-entry.css'

export function RoleSessionPanelEntry({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <SessionPanelEntry record={record} type="Role" className="role-session-panel-entry"
    labels={['Name', 'Permitted acts', 'Administrator', 'Scope', 'Revision']} />
}
