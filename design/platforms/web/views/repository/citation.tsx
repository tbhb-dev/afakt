import React from 'react'
import { Citation, type RecordData } from '../record-surfaces'
import './citation.css'

export function RepositoryCitation({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <Citation record={record} type="Repository" className="repository-citation"
    labels={['Name', 'Default branch', 'Owner', 'Visibility', 'Provider node']} />
}
