import React from 'react'
import { DeliveryExamples } from '../delivery-examples'
import { ProductCitation } from './citation'
import { ProductDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Product/Citation',
  component: ProductCitation,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <DeliveryExamples object="product" view="citation" View={ProductCitation} Detail={ProductDetail} />
)
