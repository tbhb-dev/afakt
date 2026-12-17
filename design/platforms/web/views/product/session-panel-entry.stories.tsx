import React from 'react'
import { DeliveryExamples } from '../delivery-examples'
import { ProductSessionPanelEntry } from './session-panel-entry'
import { ProductDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Product/Session panel entry',
  component: ProductSessionPanelEntry,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <DeliveryExamples object="product" view="session-panel-entry" View={ProductSessionPanelEntry} Detail={ProductDetail} />
)
