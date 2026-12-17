import React from 'react'
import { DeliveryExamplesDeliveryExamples as DeliveryExamples } from '@afakt/fixtures'
import { ProductCard } from './ProductCard'
import { ProductDetail } from '../ProductDetail/ProductDetail'

export default {
  title: 'Platforms/Web/Views/Product/Card',
  component: ProductCard,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <DeliveryExamples object="product" view="card" View={ProductCard} Detail={ProductDetail} />
)
