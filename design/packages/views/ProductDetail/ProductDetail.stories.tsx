import React from 'react'
import { DeliveryExamplesDeliveryExamples as DeliveryExamples } from '@afakt/fixtures'
import { ProductDetail } from './ProductDetail'

export default {
  title: 'Platforms/Web/Views/Product/Detail',
  component: ProductDetail,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <DeliveryExamples object="product" view="detail" View={ProductDetail} Detail={ProductDetail} />
)
