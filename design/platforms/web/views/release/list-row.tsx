import React from 'react'
import { ListRow, type RecordData } from '../record-surfaces'
import './list-row.css'

export function ReleaseListRow({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <ListRow record={record} type="Release" className="release-list-row"
    labels={['Version', 'Destination results', 'Publisher', 'Artifact digest', 'Tag time']} />
}
