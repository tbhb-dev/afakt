import React from 'react'
import { ListRow, type RecordData } from '@afakt/ui'
import './ResearchListRow.css'

export function ResearchListRow({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <ListRow record={record} type="Research" className="research-list-row"
    labels={['Question', 'Source summary', 'Investigator', 'Report', 'Source dates']} />
}
