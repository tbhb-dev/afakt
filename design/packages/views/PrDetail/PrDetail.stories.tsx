import React from 'react'
import { DeliveryExamplesDeliveryExamples as DeliveryExamples } from '@afakt/fixtures'
import { PRDetail } from './PrDetail'

export default {
  title: 'Platforms/Web/Views/PR/Detail',
  component: PRDetail,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <DeliveryExamples object="pr" view="detail" View={PRDetail} Detail={PRDetail} />
)
