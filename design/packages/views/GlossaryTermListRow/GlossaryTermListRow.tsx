import React from 'react'
import { ListRow, type RecordData } from '@afakt/ui'
import './GlossaryTermListRow.css'

export function GlossaryTermListRow({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <ListRow record={record} type="Glossary term" className="glossary-term-list-row"
    labels={['Term', 'Definition', 'Editor', 'Domain', 'Revision']} />
}
