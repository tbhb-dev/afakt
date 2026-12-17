import React from 'react'
import { DeliveryExamples } from '../delivery-examples'
import { RequestCard } from './card'
import { RequestDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Request/Card',
  component: RequestCard,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <DeliveryExamples object="request" view="card" View={RequestCard} Detail={RequestDetail} />
)
