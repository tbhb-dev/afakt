import React from 'react'
import { SessionPanelEntry, type RecordData } from '@afakt/ui'
import './FeatureSessionPanelEntry.css'

export function FeatureSessionPanelEntry({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <SessionPanelEntry record={record} type="Feature" className="feature-session-panel-entry"
    labels={['Behavior', 'Acceptance criteria', 'Owner', 'User goal', 'Criteria revision']} />
}
