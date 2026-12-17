import React from 'react'
import { ListRow, type RecordData } from '../record-surfaces'
import './list-row.css'

export function PolicyListRow({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <ListRow record={record} type="Policy" className="policy-list-row"
    labels={['Name', 'Effect', 'Policy owner', 'Conditions', 'Revision']} />
}
