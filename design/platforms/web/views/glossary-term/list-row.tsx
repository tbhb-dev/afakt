import React from 'react'
import { ListRow, type RecordData } from '../record-surfaces'
import './list-row.css'

export function GlossaryTermListRow({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <ListRow record={record} type="Glossary term" className="glossary-term-list-row"
    labels={['Term', 'Definition', 'Editor', 'Domain', 'Revision']} />
}
