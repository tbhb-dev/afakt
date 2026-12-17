import React from 'react'
import { DeliveryExamplesDeliveryExamples as DeliveryExamples } from '@afakt/fixtures'
import { ProductListRow } from './ProductListRow'
import { ProductDetail } from '../ProductDetail/ProductDetail'

export default {
  title: 'Platforms/Web/Views/Product/List row',
  component: ProductListRow,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <DeliveryExamples object="product" view="list-row" View={ProductListRow} Detail={ProductDetail} />
)
