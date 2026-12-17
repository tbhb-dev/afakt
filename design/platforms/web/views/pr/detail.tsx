import React from 'react'
import { Detail, type RecordData } from '../record-surfaces'
import './detail.css'

export function PRDetail({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <Detail record={record} type="PR" className="pr-detail"
    labels={['Title', 'Head revision', 'Author', 'Base branch', 'Provider number']}
    action="Request review" role="author or delegated agent" />
}
