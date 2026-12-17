import React from 'react'
import { DeliveryExamples } from '../delivery-examples'
import { PRCard } from './card'
import { PRDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/PR/Card',
  component: PRCard,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <DeliveryExamples object="pr" view="card" View={PRCard} Detail={PRDetail} />
)
