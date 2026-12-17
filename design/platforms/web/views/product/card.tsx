import React from 'react'
import { Card, type RecordData } from '../record-surfaces'

export function ProductCard({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <Card record={record} type="Product" className="product-card"
    labels={['Name', 'Purpose', 'Owner', 'Live version', 'Catalog key']} />
}
