import React from 'react'
import { Detail, type RecordData } from '../record-surfaces'
import './detail.css'

export function PolicyDetail({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <Detail record={record} type="Policy" className="policy-detail"
    labels={['Name', 'Effect', 'Policy owner', 'Conditions', 'Revision']}
    action="Propose revision" role="policy owner" />
}
