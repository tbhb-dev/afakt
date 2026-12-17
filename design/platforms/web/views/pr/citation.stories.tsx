import React from 'react'
import { DeliveryExamples } from '../delivery-examples'
import { PRCitation } from './citation'
import { PRDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/PR/Citation',
  component: PRCitation,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <DeliveryExamples object="pr" view="citation" View={PRCitation} Detail={PRDetail} />
)
