import React from 'react'
import { Citation, type RecordData } from '../record-surfaces'
import './citation.css'

export function ProductCitation({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <Citation record={record} type="Product" className="product-citation"
    labels={['Name', 'Purpose', 'Owner', 'Live version', 'Catalog key']} />
}
