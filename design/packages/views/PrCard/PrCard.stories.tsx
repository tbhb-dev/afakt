import React from 'react'
import { DeliveryExamplesDeliveryExamples as DeliveryExamples } from '@afakt/fixtures'
import { PRCard } from './PrCard'
import { PRDetail } from '../PrDetail/PrDetail'

export default {
  title: 'Platforms/Web/Views/PR/Card',
  component: PRCard,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <DeliveryExamples object="pr" view="card" View={PRCard} Detail={PRDetail} />
)
