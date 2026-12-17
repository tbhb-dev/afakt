import React from 'react'
import { Detail, type RecordData } from '@afakt/ui'
import './ResearchDetail.css'

export function ResearchDetail({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <Detail record={record} type="Research" className="research-detail"
    labels={['Question', 'Source summary', 'Investigator', 'Report', 'Source dates']}
    action="Publish report" role="investigator" />
}
