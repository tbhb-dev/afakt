import React from 'react'
import { Detail, type RecordData } from '../record-surfaces'
import './detail.css'

export function ObjectiveDetail({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <Detail record={record} type="Objective" className="objective-detail"
    labels={['Outcome', 'Target', 'Owner', 'Period', 'Baseline date']}
    action="Update target" role="owner" />
}
