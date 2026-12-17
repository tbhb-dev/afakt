import React from 'react'
import { DeliveryExamplesDeliveryExamples as DeliveryExamples } from '@afakt/fixtures'
import { RequestDetail } from './RequestDetail'

export default {
  title: 'Platforms/Web/Views/Request/Detail',
  component: RequestDetail,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <DeliveryExamples object="request" view="detail" View={RequestDetail} Detail={RequestDetail} />
)
