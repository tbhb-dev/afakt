import React from 'react'
import { Detail, type RecordData } from '../record-surfaces'
import './detail.css'

export function EstimateDetail({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <Detail record={record} type="Estimate" className="estimate-detail"
    labels={['Scope label', 'Value', 'Estimator', 'Unit', 'Scope revision']}
    action="Revise forecast" role="estimator" />
}
