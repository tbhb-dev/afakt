import React from 'react'
import { Detail, type RecordData } from '@afakt/ui'
import './ImprovementDetail.css'

export function ImprovementDetail({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <Detail record={record} type="Improvement" className="improvement-detail"
    labels={['Prediction', 'SLO fault class', 'Maker', 'Measured rate', 'Trigger generation']}
    action="Nominate candidate" role="operator" />
}
