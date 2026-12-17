import React from 'react'
import { Detail, type RecordData } from '../record-surfaces'
import './detail.css'

export function KeyResultDetail({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <Detail record={record} type="Key result" className="key-result-detail"
    labels={['Measure', 'Progress', 'Owner', 'Target', 'Score time']}
    action="Record score" role="owner" />
}
