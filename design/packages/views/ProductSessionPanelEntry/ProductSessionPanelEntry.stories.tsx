import React from 'react'
import { DeliveryExamplesDeliveryExamples as DeliveryExamples } from '@afakt/fixtures'
import { ProductSessionPanelEntry } from './ProductSessionPanelEntry'
import { ProductDetail } from '../ProductDetail/ProductDetail'

export default {
  title: 'Platforms/Web/Views/Product/Session panel entry',
  component: ProductSessionPanelEntry,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <DeliveryExamples object="product" view="session-panel-entry" View={ProductSessionPanelEntry} Detail={ProductDetail} />
)
