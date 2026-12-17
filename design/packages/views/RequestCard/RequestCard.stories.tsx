import React from 'react'
import { DeliveryExamplesDeliveryExamples as DeliveryExamples } from '@afakt/fixtures'
import { RequestCard } from './RequestCard'
import { RequestDetail } from '../RequestDetail/RequestDetail'

export default {
  title: 'Platforms/Web/Views/Request/Card',
  component: RequestCard,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <DeliveryExamples object="request" view="card" View={RequestCard} Detail={RequestDetail} />
)
