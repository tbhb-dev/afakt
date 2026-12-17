import React from 'react'
import { Detail, type RecordData } from '@afakt/ui'
import './FeatureDetail.css'

export function FeatureDetail({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <Detail record={record} type="Feature" className="feature-detail"
    labels={['Behavior', 'Acceptance criteria', 'Owner', 'User goal', 'Criteria revision']}
    action="Propose criteria" role="owner or delegated agent" />
}
