import React from 'react'
import { DeliveryExamples } from '../delivery-examples'
import { RequestDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Request/Detail',
  component: RequestDetail,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <DeliveryExamples object="request" view="detail" View={RequestDetail} Detail={RequestDetail} />
)
