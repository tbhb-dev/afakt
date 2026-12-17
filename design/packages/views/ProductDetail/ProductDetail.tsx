import React from 'react'
import { Detail, type RecordData } from '@afakt/ui'
import './ProductDetail.css'

export function ProductDetail({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <Detail record={record} type="Product" className="product-detail"
    labels={['Name', 'Purpose', 'Owner', 'Live version', 'Catalog key']}
    action="Edit purpose" role="catalog owner" />
}
