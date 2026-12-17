import React from 'react'
import { DeliveryExamples } from '../delivery-examples'
import { ProductCard } from './card'
import { ProductDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Product/Card',
  component: ProductCard,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <DeliveryExamples object="product" view="card" View={ProductCard} Detail={ProductDetail} />
)
