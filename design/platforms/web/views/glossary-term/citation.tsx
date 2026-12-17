import React from 'react'
import { Citation, type RecordData } from '../record-surfaces'
import './citation.css'

export function GlossaryTermCitation({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <Citation record={record} type="Glossary term" className="glossary-term-citation"
    labels={['Term', 'Definition', 'Editor', 'Domain', 'Revision']} />
}
