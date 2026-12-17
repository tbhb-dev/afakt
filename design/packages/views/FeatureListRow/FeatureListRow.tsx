import React from 'react'
import { ListRow, type RecordData } from '@afakt/ui'
import './FeatureListRow.css'

export function FeatureListRow({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <ListRow record={record} type="Feature" className="feature-list-row"
    labels={['Behavior', 'Acceptance criteria', 'Owner', 'User goal', 'Criteria revision']} />
}
