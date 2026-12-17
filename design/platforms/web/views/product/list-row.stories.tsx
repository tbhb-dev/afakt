import React from 'react'
import { DeliveryExamples } from '../delivery-examples'
import { ProductListRow } from './list-row'
import { ProductDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Product/List row',
  component: ProductListRow,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <DeliveryExamples object="product" view="list-row" View={ProductListRow} Detail={ProductDetail} />
)
