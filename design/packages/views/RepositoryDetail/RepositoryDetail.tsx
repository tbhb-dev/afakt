import React from 'react'
import { Detail, type RecordData } from '@afakt/ui'
import './RepositoryDetail.css'

export function RepositoryDetail({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <Detail record={record} type="Repository" className="repository-detail"
    labels={['Name', 'Default branch', 'Owner', 'Visibility', 'Provider node']}
    action="Link component" role="maintainer" />
}
