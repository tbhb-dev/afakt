import React from 'react'
import { DeliveryExamplesDeliveryExamples as DeliveryExamples } from '@afakt/fixtures'
import { ProductCitation } from './ProductCitation'
import { ProductDetail } from '../ProductDetail/ProductDetail'

export default {
  title: 'Platforms/Web/Views/Product/Citation',
  component: ProductCitation,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <DeliveryExamples object="product" view="citation" View={ProductCitation} Detail={ProductDetail} />
)
