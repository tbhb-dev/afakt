import React from 'react'
import { ListRow, type RecordData } from '@afakt/ui'
import './PrListRow.css'

export function PRListRow({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <ListRow record={record} type="PR" className="pr-list-row"
    labels={['Title', 'Head revision', 'Author', 'Base branch', 'Provider number']} />
}
