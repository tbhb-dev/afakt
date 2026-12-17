import React from 'react'
import { DeliveryExamplesDeliveryExamples as DeliveryExamples } from '@afakt/fixtures'
import { RequestCitation } from './RequestCitation'
import { RequestDetail } from '../RequestDetail/RequestDetail'

export default {
  title: 'Platforms/Web/Views/Request/Citation',
  component: RequestCitation,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <DeliveryExamples object="request" view="citation" View={RequestCitation} Detail={RequestDetail} />
)
