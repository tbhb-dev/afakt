import React from 'react'
import { SessionPanelEntry, type RecordData } from '@afakt/ui'
import './ProductSessionPanelEntry.css'

export function ProductSessionPanelEntry({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <SessionPanelEntry record={record} type="Product" className="product-session-panel-entry"
    labels={['Name', 'Purpose', 'Owner', 'Live version', 'Catalog key']} />
}
