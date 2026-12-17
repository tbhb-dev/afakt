import React from 'react'
import { DeliveryExamples } from '../delivery-examples'
import { RequestCitation } from './citation'
import { RequestDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Request/Citation',
  component: RequestCitation,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <DeliveryExamples object="request" view="citation" View={RequestCitation} Detail={RequestDetail} />
)
