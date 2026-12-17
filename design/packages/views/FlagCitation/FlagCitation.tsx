import React from 'react'
import { Citation, type RecordData } from '@afakt/ui'
import './FlagCitation.css'

export function FlagCitation({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <Citation record={record} type="Flag" className="flag-citation"
    labels={['Key', 'Allocation', 'Maintainer', 'Fallback', 'Rule revision']} />
}
