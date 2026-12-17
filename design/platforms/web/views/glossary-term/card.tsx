import React from 'react'
import { Card, type RecordData } from '../record-surfaces'
import './card.css'

export function GlossaryTermCard({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <Card record={record} type="Glossary term" className="glossary-term-card"
    labels={['Term', 'Definition', 'Editor', 'Domain', 'Revision']} />
}
