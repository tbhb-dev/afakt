import React from 'react'
import { SessionPanelEntry, type RecordData } from '@afakt/ui'
import './GlossaryTermSessionPanelEntry.css'

export function GlossaryTermSessionPanelEntry({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <SessionPanelEntry record={record} type="Glossary term" className="glossary-term-session-panel-entry"
    labels={['Term', 'Definition', 'Editor', 'Domain', 'Revision']} />
}
