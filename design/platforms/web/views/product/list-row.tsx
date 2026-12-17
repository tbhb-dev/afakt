import React from 'react'
import { ListRow, type RecordData } from '../record-surfaces'
import './list-row.css'

export function ProductListRow({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <ListRow record={record} type="Product" className="product-list-row"
    labels={['Name', 'Purpose', 'Owner', 'Live version', 'Catalog key']} />
}
