import React from 'react'
import { Detail, type RecordData } from '../record-surfaces'
import './detail.css'

export function GlossaryTermDetail({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <Detail record={record} type="Glossary term" className="glossary-term-detail"
    labels={['Term', 'Definition', 'Editor', 'Domain', 'Revision']}
    action="Edit definition" role="editor" />
}
