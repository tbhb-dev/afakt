import React from 'react'
import { DeliveryExamples } from '../delivery-examples'
import { ProductDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Product/Detail',
  component: ProductDetail,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <DeliveryExamples object="product" view="detail" View={ProductDetail} Detail={ProductDetail} />
)
